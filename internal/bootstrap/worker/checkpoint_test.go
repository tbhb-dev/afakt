// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package worker_test

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const intoPush = 200 * time.Millisecond

var errPush = errors.New("the Git server is away")

// supervised is a guest whose session sees its supervisor exit.
type supervised interface {
	port.Guest

	Done() <-chan struct{}
}

// checkpointed provides a real guest handle, whose stand-in guest is healthy,
// and takes its pushes.
type checkpointed struct {
	supervised

	push func(context.Context) error
}

func (checkpointed) Health(context.Context) error { return nil }

func (checkpointed) ExtractArchive(context.Context, int64, io.Writer) error {
	return workload.ErrArchiveTooLarge
}

//nolint:ireturn // VMProvider contract.
func (c checkpointed) Launch(context.Context, workload.WorkloadSpec) (port.Guest, error) {
	return c, nil
}

func (checkpointed) Discard(context.Context, workload.WorkloadSpec) error { return nil }

func (c checkpointed) PushWIP(ctx context.Context, _ port.Guest, _ string) error {
	return c.push(ctx)
}

func pushed(context.Context) error { return nil }

func refused(context.Context) error { return errPush }

func hanging(ctx context.Context) error {
	<-ctx.Done()

	return errors.Join(ctx.Err())
}

type checkpointCase struct {
	push    func(context.Context) error
	archive io.Writer
	ttl     time.Duration
	revoke  bool
	crash   bool // The supervisor exits during the push.
	want    error
	kept    bool
}

// A checkpoint deletes the work only once it's stored elsewhere. Otherwise the
// disk stays, and the error says where.
func TestCheckpointKeepsUnpushedWork(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]checkpointCase{
		"push works":          {pushed, nil, 0, false, false, nil, false},
		"push fails":          {refused, nil, 0, false, false, errPush, true},
		"expires in the push": {hanging, nil, intoPush, false, false, context.Canceled, true},
		"revoked in the push": {hanging, nil, 0, true, false, context.Canceled, false},
		"crash in the push":   {hanging, nil, 0, false, true, context.Canceled, true},
		"archive fails":       {pushed, io.Discard, 0, false, false, workload.ErrArchiveTooLarge, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkCheckpoint(t, test)
		})
	}
}

func checkCheckpoint(t *testing.T, test checkpointCase) {
	t.Helper()

	const work = "a day of work"

	guest, end := adopted(t)
	fake := checkpointed{supervised: guest, push: func(ctx context.Context) error {
		if test.crash {
			end()
		}

		return test.push(ctx)
	}}
	disk := fake.WorkDisk()
	check(t, os.WriteFile(disk, []byte(work), 0o600))

	var (
		store  fixture
		spec   workload.WorkloadSpec
		limits app.Limits
	)

	spec.TTL = test.ttl

	session, err := app.Create(t.Context(), fake, &store, "lease", 1, spec, limits)
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	if test.revoke {
		time.AfterFunc(intoPush, func() { _ = session.Revoke(context.Background()) })
	}

	err = session.Checkpoint(t.Context(), fake, "refs/wip/agent", test.archive, 0)
	data, _ := os.ReadFile(disk) //nolint:gosec // The test's own directory.
	said := err != nil && strings.Contains(err.Error(), "still on the disk "+disk)

	if !errors.Is(err, test.want) || said != test.kept || (string(data) == work) != test.kept {
		t.Fatalf("checkpoint: %v, disk: %q", err, data)
	}
}

// adopted returns the handle of a workload with a stand-in supervisor, which
// accepts one stop, reports a save and ends. The returned function ends it before.
//
//nolint:ireturn // The provider returns the Guest port.
func adopted(t *testing.T) (supervised, func()) {
	t.Helper()

	// t.TempDir is too long for a socket address under Bazel.
	state, err := os.MkdirTemp("/tmp", "push") //nolint:usetesting // See above.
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

	end := func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", filepath.Join(dir, "control"))
	check(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		request := make([]byte, 33) // The key and the operation.
		_, _ = io.ReadFull(conn, request)
		_, _ = conn.Write([]byte{request[32], 's'})
		_ = conn.Close()

		end()
	}()

	adopted, err := provider.Adopt("one")
	check(t, err)

	guest, ok := adopted.(supervised)
	if !ok {
		t.Fatal("the guest doesn't tell when its supervisor exits")
	}

	return guest, end
}
