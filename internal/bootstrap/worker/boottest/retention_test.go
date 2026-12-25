// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package boottest_test

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Safety: a boot's attempt has more time than one download, so Temporal never ends
// a download that has time left. The limit that all attempts share isn't shorter
// than one attempt's. It's in this file, because Windows doesn't build vmprovider.
func TestBootOutlastsDownload(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	check(t, err)

	defer func() { _ = store.Close() }()

	srv := temporalserver.Start("test")
	defer srv.Stop()

	conn := srv.GetDefaultClient()
	provider := &injector{VMProvider: vmprovidertest.NewFake(0)}

	defer register(t, conn, store, provider)()

	request := resource()
	workflowID := "workload/" + request.Workload.ID
	check(t, start(ctx, conn, request))
	check(t, conn.GetWorkflow(ctx, workflowID, "").Get(ctx, nil))

	var shared, attempt time.Duration

	history := conn.GetWorkflowHistory(
		ctx, workflowID, "", false, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT,
	)
	for history.HasNext() {
		event, err := history.Next()
		check(t, err)

		scheduled := event.GetActivityTaskScheduledEventAttributes()
		if scheduled.GetActivityType().GetName() == "CreateWorkload" {
			shared = scheduled.GetScheduleToCloseTimeout().AsDuration()
			attempt = scheduled.GetStartToCloseTimeout().AsDuration()
		}
	}

	if attempt <= vmprovider.DownloadLimit || shared < attempt {
		t.Fatalf("all attempts have %s, one has %s, and one download has %s",
			shared, attempt, vmprovider.DownloadLimit)
	}
}

// retained provides a real guest handle, whose stand-in guest is healthy.
type retained struct{ port.Guest }

func (retained) Health(context.Context) error { return nil }

//nolint:ireturn // VMProvider contract.
func (r retained) Launch(context.Context, workload.WorkloadSpec) (port.Guest, error) {
	return r, nil
}

func (retained) Discard(context.Context, workload.WorkloadSpec) error { return nil }

// The end of a lease deletes the work only when it's revoked. The disk of a
// guest that nobody manages stays too, also after a save that nobody confirmed.
func TestTerminateKeepsWork(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		result byte
		end    func(*app.Session, context.Context) error
		want   error
		kept   bool
	}{
		"saved":       {'s', (*app.Session).Terminate, nil, true},
		"unconfirmed": {'u', (*app.Session).Terminate, workload.ErrUnsaved, true},
		"revoked":     {'s', (*app.Session).Revoke, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const work = "a day of work"

			guest, disk := adopted(t, test.result)
			check(t, os.WriteFile(disk, []byte(work), 0o600))

			var (
				store  fixture
				spec   workload.WorkloadSpec
				limits app.Limits
			)

			fake := retained{guest}

			session, err := app.Create(t.Context(), fake, &store, "lease", 1, spec, limits)
			if err != nil || session == nil {
				t.Fatal(err)

				return
			}

			err = test.end(session, t.Context())
			data, _ := os.ReadFile(disk) //nolint:gosec // The test's own directory.

			if !errors.Is(err, test.want) || (string(data) == work) != test.kept {
				t.Fatalf("end: %v, disk: %q", err, data)
			}
		})
	}
}

// adopted returns the handle of a workload with a stand-in supervisor, which
// accepts one stop, reports the result of its save and ends. The path is the
// workspace disk's.
//
//nolint:ireturn // The provider returns the Guest port.
func adopted(t *testing.T, result byte) (port.Guest, string) {
	t.Helper()

	// t.TempDir is too long for a socket address under Bazel.
	state, err := os.MkdirTemp("/tmp", "keep") //nolint:usetesting // See above.
	check(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(state) })

	var provider vmprovider.Provider

	provider.State = state
	dir := provider.Folder("one")
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	record := `{"Key":"` + key + `","Spec":{"Labels":{"afakt.workload":"one"}}}`

	check(t, os.Mkdir(dir, 0o700))
	check(t, os.WriteFile(filepath.Join(dir, "spec"), []byte(record), 0o600))

	//nolint:gosec // The owner lock is inside the test directory.
	lock, err := os.Create(filepath.Join(dir, "owner"))
	check(t, err)
	t.Cleanup(func() { _ = lock.Close() })
	check(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", filepath.Join(dir, "control"))
	check(t, err)

	ended := make(chan struct{})

	t.Cleanup(func() {
		_ = listener.Close()

		<-ended // The supervisor still uses the lock, which closes next.
	})

	go func() {
		defer close(ended)

		conn, err := listener.Accept()
		if err != nil {
			return
		}

		request := make([]byte, 33) // The key and the operation.
		_, _ = io.ReadFull(conn, request)
		_, _ = conn.Write([]byte{request[32], result})
		_ = conn.Close()
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	}()

	guest, err := provider.Adopt("one")
	check(t, err)

	return guest, filepath.Join(dir, "work")
}
