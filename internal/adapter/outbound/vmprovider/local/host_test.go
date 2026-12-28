// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/folders"
)

// newHost returns a host with folders of its own, and the folder of the workload with
// this ID. The folder of a test is too long for a socket's address under Bazel.
func newHost(t *testing.T, workloadID string) (local.Host, string) {
	t.Helper()

	err := local.Unavailable()
	if err != nil {
		t.Skip(err)
	}

	state, err := os.MkdirTemp("/tmp", "held") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(state) })

	var (
		here     local.Host
		paths    folders.Folders
		provider vmprovider.Provider
	)

	paths.State, provider.State = state, state
	here.Folders = func(context.Context) (folders.Folders, error) { return paths, nil }

	return here, provider.Folder(workloadID)
}

// A command for a workload that isn't there names it, and leaves nothing behind.
func TestUnknownWorkload(t *testing.T) {
	t.Parallel()

	here, dir := newHost(t, "missing")

	_, viewed := here.View(t.Context(), "missing")
	_, entered := here.Enter(t.Context(), "missing", time.Minute)
	deleted := here.Delete(t.Context(), "missing")

	for call, err := range map[string]error{"view": viewed, "enter": entered, "delete": deleted} {
		if !errors.Is(err, os.ErrNotExist) ||
			!strings.Contains(fmt.Sprint(err), `no such local workload "missing"`) {
			t.Errorf("%s: %v", call, err)
		}
	}

	found, listed := here.List(t.Context())
	waited := here.Wait(t.Context(), t.Logf, "missing")
	_, made := os.Stat(dir)

	if len(found) != 0 || errors.Join(listed, waited) != nil || !errors.Is(made, os.ErrNotExist) {
		t.Errorf("found %v, %v, %v, %v", found, listed, waited, made)
	}
}

// If the folders can't be found, each call says why and looks nowhere else.
func TestMissingFolders(t *testing.T) {
	t.Parallel()

	here, _ := newHost(t, "missing")
	here.Folders = func(context.Context) (folders.Folders, error) {
		var none folders.Folders

		return none, os.ErrInvalid
	}

	guest, entered := here.Enter(t.Context(), "missing", time.Minute)
	_, ended, exited := here.Exited(t.Context(), "missing")
	_, viewed := here.View(t.Context(), "missing")
	_, listed := here.List(t.Context())

	for call, err := range map[string]error{
		"enter": entered, "exited": exited, "view": viewed, "list": listed,
		"delete": here.Delete(t.Context(), "missing"),
		"wait":   here.Wait(t.Context(), t.Logf, "missing"),
	} {
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("%s: %v", call, err)
		}
	}

	if guest != nil || ended {
		t.Errorf("got the guest %v, ended %t", guest, ended)
	}
}

// A folder without a lock is a lost workload, unless it has an exit record: then
// its command has ended. No supervisor or helper is needed.
func TestLostWorkload(t *testing.T) {
	t.Parallel()

	here, dir := newHost(t, "gone")

	err := errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"),
			[]byte(`{"Spec":{"Labels":{"afakt.workload":"gone"}}}`), 0o600),
		os.WriteFile(filepath.Join(dir, "exited"), []byte("5"), 0o600),
		os.WriteFile(filepath.Join(dir, "supervisor.log"),
			[]byte("serve: the workload ended: the VM failed\n"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	status, ended, err := here.Exited(t.Context(), "gone")
	if status != 5 || !ended || err != nil {
		t.Fatal(status, ended, err)
	}

	for _, want := range []string{
		"has ended with status 5",
		"is lost: its supervisor is gone: the workload ended: the VM failed: run '",
	} {
		_, err = here.Enter(t.Context(), "gone", time.Minute)

		if !errors.Is(err, workload.ErrStopped) || !strings.Contains(err.Error(), want) {
			t.Fatalf("enter without %q: %v", want, err)
		}

		_ = os.Remove(filepath.Join(dir, "exited")) // The second pass has no record.
	}

	_, statErr := os.Stat(dir)

	err = errors.Join(statErr, here.Delete(t.Context(), "gone"))
	_, statErr = os.Stat(dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal(err, statErr)
	}
}

// While a process holds the owner lock, delete keeps the folder and says to try
// again. An exclusive lock is a supervisor's, which has no socket while it boots.
func TestHeldLock(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		mode    files.Mode
		booting bool
	}{
		"supervisor": {files.Exclusive, true},
		"reader":     {files.Shared, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			here, dir, _ := heldFolder(t, test.mode)

			if test.booting {
				_, err := here.Enter(t.Context(), "held", time.Second)
				if err == nil || !strings.Contains(err.Error(), `"held" is still booting: wait`) {
					t.Fatalf("enter: %v", err)
				}
			}

			err := here.Delete(t.Context(), "held")
			_, statErr := os.Stat(dir)

			if statErr != nil || err == nil ||
				!strings.Contains(err.Error(), "run the command again") {
				t.Fatalf("delete: %v, %v", err, statErr)
			}
		})
	}
}

// heldFolder makes the folder of the workload "held" and locks it in mode until
// the returned function runs.
func heldFolder(t *testing.T, mode files.Mode) (local.Host, string, func()) {
	t.Helper()

	here, dir := newHost(t, "held")
	record := `{"Key":"` + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))) +
		`","Spec":{"Labels":{"afakt.workload":"held"}}}`

	err := errors.Join(
		os.MkdirAll(dir, 0o700),
		os.WriteFile(filepath.Join(dir, "spec"), []byte(record), 0o600),
		os.WriteFile(filepath.Join(dir, "owner"), nil, 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := host.New().TryLock(filepath.Join(dir, "owner"), mode)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	// A test's supervisor can end while the test does.
	end := sync.OnceFunc(func() { _ = lock.Unlock() })
	t.Cleanup(end)

	return here, dir, end
}

// heldSocket is heldFolder with the control socket of a supervisor.
func heldSocket(t *testing.T) (local.Host, string, net.Listener, func()) {
	t.Helper()

	here, dir, end := heldFolder(t, files.Exclusive)

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", filepath.Join(dir, "control"))
	if err != nil {
		panic(err) // As above.
	}

	t.Cleanup(func() { _ = listener.Close() })

	return here, dir, listener, end
}

// ignore takes each request without an answer, as a supervisor does that hangs. It
// passes on the operation, and accepts a kill.
func ignore(t *testing.T, listener net.Listener, asked chan<- byte, end func()) {
	t.Helper()

	for conn, err := listener.Accept(); err == nil && conn != nil; conn, err = listener.Accept() {
		t.Cleanup(func() { _ = conn.Close() })

		request := make([]byte, 33) // The key and the operation.
		_, _ = io.ReadFull(conn, request)

		asked <- request[32]

		if request[32] == 'K' {
			_, _ = conn.Write(request[32:])

			end()
		}
	}
}

// A command gives up on a workload that takes its question and doesn't answer. It
// leaves the workload running, and a delete still ends it.
func TestSilentWorkload(t *testing.T) {
	t.Parallel()

	here, _, listener, end := heldSocket(t)
	asked := make(chan byte, 8)

	go ignore(t, listener, asked, end)

	_, err := here.Enter(t.Context(), "held", 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), `"held": it's running and doesn't answer`) {
		t.Fatal(err)
	}

	// The end of the context ends a longer wait.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	operations := []byte{<-asked}

	go func() { operations = append(operations, <-asked); cancel() }()

	_, err = here.Enter(ctx, "held", time.Minute)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	found, err := here.List(t.Context())

	err = errors.Join(err, here.Delete(t.Context(), "held"))
	if err != nil || string(operations) != "RR" || len(found) != 1 ||
		found[0].State != workload.LocalRunning {
		t.Fatalf("operations %q left %+v: %v", operations, found, err)
	}
}

// Once the main process has ended, no command asks the supervisor anymore, whose
// virtual machine then stops. The end is also the reason if it comes during the wait.
func TestEndedWorkload(t *testing.T) {
	t.Parallel()

	here, dir, listener, end := heldSocket(t)
	asked, enter := make(chan byte, 8), func() string {
		_, err := here.Enter(t.Context(), "held", 100*time.Millisecond)
		if !errors.Is(err, workload.ErrStopped) {
			t.Errorf("enter: %v", err)
		}

		return fmt.Sprint(err)
	}

	recorded := make(chan error, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			recorded <- err

			return
		}

		defer func() { _ = conn.Close() }()

		recorded <- os.WriteFile(filepath.Join(dir, "exited"), []byte("7"), 0o600)

		ignore(t, listener, asked, end)
	}()

	const want = `workload "held": its main process has ended with status 7`

	during, after := enter(), enter()

	err := <-recorded
	if err != nil || !strings.HasPrefix(during, want) || during != after || len(asked) != 0 {
		t.Errorf("during %q, after %q, %d questions after the end: %v",
			during, after, len(asked), err)
	}
}

// A supervisor ends with its main process, which can be at any moment of a delete.
// The folder goes all the same.
func TestDeleteEndingWorkload(t *testing.T) {
	t.Parallel()

	for round := range 60 {
		here, dir, listener, end := heldSocket(t)

		go func() {
			// Each round ends it a little later, up to about the time of a delete.
			time.Sleep(time.Duration(round) * 10 * time.Microsecond)
			end()

			_ = listener.Close()
		}()

		err := here.Delete(t.Context(), "held")
		_, statErr := os.Stat(dir)

		if err != nil || !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("round %d: %v, %v", round, err, statErr)
		}
	}
}

// A locked disk fails the deletion of a running workload. The error names the
// command that deletes the rest, and that command then works.
func TestDeleteLockedDisk(t *testing.T) {
	t.Parallel()

	here, dir, listener, end := heldSocket(t)
	locked := filepath.Join(dir, "locked")
	disk := filepath.Join(locked, "work")

	err := errors.Join(os.Mkdir(locked, 0o700), os.WriteFile(disk, nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = root.Chmod("locked", 0o700)
		_ = root.Close()
	})

	err = root.Chmod("locked", 0o500)
	if err != nil {
		t.Fatal(err)
	}

	go acceptKill(listener, end)

	err = here.Delete(t.Context(), "held")
	want := dir + " is still there: unlinkat " + disk + ": permission denied: " +
		"fix that, and run 'afakt workload delete --local held'"

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("delete with a locked disk: %v", err)
	}

	old := time.Now().Add(-time.Minute) // As if someone had taken a moment.
	err = errors.Join(root.Chmod("locked", 0o700), os.Chtimes(dir, old, old),
		here.Delete(t.Context(), "held"))
	_, statErr := os.Stat(dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("delete again: %v, %v", err, statErr)
	}
}

// acceptKill accepts one kill as a supervisor does, then ends.
func acceptKill(listener net.Listener, end func()) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	request := make([]byte, 33) // The key and the operation.
	_, _ = io.ReadFull(conn, request)
	_, _ = conn.Write(request[32:])
	_ = conn.Close()

	end()
}
