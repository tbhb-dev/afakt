// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Write the private folder records.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const originalWork = "data"

// localFolder makes the folder of the workload "one". The returned function
// drops the owner lock, as a supervisor's end does. Only the test's own goroutine
// calls it, and the cleanup does so if the test didn't.
func localFolder(t *testing.T) (Provider, func()) {
	t.Helper()

	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}

	// t.TempDir is too long for a socket address under Bazel.
	state, err := os.MkdirTemp("/tmp", "lost") //nolint:usetesting // See above.
	check(err)
	t.Cleanup(func() { _ = os.RemoveAll(state) })

	var provider Provider

	provider.State = state
	dir := provider.Folder("one")
	check(os.Mkdir(dir, privateDir))

	path := filepath.Join(dir, ownerLock)
	check(atomicfile.Create(path))
	lock, err := host.New().TryLock(path, files.Exclusive)
	check(err)

	end := sync.OnceFunc(func() {
		err := lock.Unlock()
		if err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(end)

	var record boot

	record.Key = make([]byte, control.KeySize)
	record.Spec.Labels = map[string]string{idLabel: "one"}

	check(writeBoot(dir, record))
	check(os.WriteFile(filepath.Join(dir, workDisk), []byte(originalWork), privateFile))
	check(os.MkdirAll(filepath.Join(dir, bootDir, "oci"), privateDir))
	check(os.WriteFile(filepath.Join(dir, bootDir, signedInitrd), []byte("key"), privateFile))
	check(os.Link(filepath.Join(dir, bootDir, signedInitrd), filepath.Join(state, "key")))
	check(os.WriteFile(provider.supervisorLog(dir), nil, privateFile))

	return provider, end
}

// checkBoot checks whether the workload "one" has boot files, and whether the guest's
// key is in any file.
func checkBoot(t *testing.T, provider Provider, want bool) {
	t.Helper()

	_, err := os.Stat(filepath.Join(provider.Folder("one"), bootDir, "oci"))
	if (err == nil) != want {
		t.Errorf("boot files: %v, want %v", err, want)
	}

	key, err := os.ReadFile(filepath.Join(provider.State, "key"))
	if err != nil || (len(key) > 0) != want {
		t.Errorf("the key's other name: %q, %v, want %v", key, err, want)
	}
}

// Only a lost workload is discarded, and asking about one removes only its boot
// files.
func TestDiscard(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	disk := filepath.Join(provider.Folder("one"), workDisk)
	provider.Logs = t.TempDir()
	log := provider.supervisorLog(provider.Folder("one"))
	writeErr := os.WriteFile(log, nil, privateFile)

	running, err := provider.Lost("one")
	held := provider.DiscardLost("one")
	specs, _, listErr := provider.Running()

	if running || errors.Join(err, listErr) != nil || !errors.Is(held, errHeld) || len(specs) != 1 {
		t.Fatalf("running: %v, %v, %v, %v, %v", running, err, held, specs, listErr)
	}

	checkBoot(t, provider, true)

	end()

	lost, err := provider.Lost("one")
	_, statErr := os.Stat(disk)

	_, logErr := os.Stat(log)

	checkBoot(t, provider, false)

	if !lost || errors.Join(err, statErr, writeErr, logErr) != nil {
		t.Fatalf("lost: %v, %v, %v", lost, err, statErr)
	}

	// A reader holds the lock only for an instant, so a discard waits for it.
	reader, readErr := host.New().
		TryLock(filepath.Join(provider.Folder("one"), ownerLock), files.Shared)

	time.AfterFunc(2*retryDelay, func() { _ = reader.Unlock() })

	err = errors.Join(readErr, provider.DiscardLost("one"))
	_, unknown := provider.Lost("one")

	_, logErr = os.Stat(log)

	if err != nil || !errors.Is(unknown, os.ErrNotExist) || !errors.Is(logErr, os.ErrNotExist) {
		t.Fatalf("discarded: %v, %v", err, unknown)
	}
}

// A folder that isn't a lost local workload keeps its disks.
func TestDiscardRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		record string
		marker bool
		want   error
	}{
		"managed record":   {`{"Managed":true}`, false, errManaged},
		"managed marker":   {`unreadable`, true, errManaged},
		"mismatched label": {`{"Spec":{"Labels":{"afakt.workload":"two"}}}`, false, os.ErrNotExist},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			dir := provider.Folder("one")
			err := os.WriteFile(filepath.Join(dir, "spec"), []byte(test.record), privateFile)

			if test.marker {
				err = errors.Join(err,
					os.WriteFile(filepath.Join(dir, "managed"), nil, privateFile))
			}

			end()

			refused := provider.DiscardLost("one")
			_, statErr := os.Stat(filepath.Join(dir, workDisk))

			if errors.Join(err, statErr) != nil || !errors.Is(refused, test.want) {
				t.Fatalf("discard: %v, %v, %v", refused, err, statErr)
			}
		})
	}
}

// A folder that can't be marked keeps its first reason, and says that the mark is missing.
func TestMarkFails(t *testing.T) {
	t.Parallel()

	var provider Provider

	provider.State = t.TempDir()
	dir := provider.Folder("one")
	// A folder stands where the mark belongs.
	err := os.MkdirAll(filepath.Join(dir, lostRecord), privateDir)

	// An old folder isn't waited for.
	old := time.Now().Add(-time.Hour)
	err = errors.Join(err, os.Chtimes(dir, old, old))
	_, stranded, runErr := provider.Running()

	if errors.Join(err, runErr) != nil || len(stranded) != 1 {
		t.Fatalf("stranded: %v, %v, %v", stranded, err, runErr)
	}

	for _, left := range stranded {
		if !errors.Is(left.Reason, errNoOwner) || !errors.Is(left.Reason, syscall.EISDIR) ||
			!strings.Contains(left.Reason.Error(), "mark the folder as lost: ") {
			t.Error(left.Reason)
		}
	}
}

// A new folder without a record may be a launch, so it's left alone for a while.
func TestDiscardYoungFolder(t *testing.T) {
	t.Parallel()

	var provider Provider

	provider.State = t.TempDir()
	dir := provider.Folder("one")
	err := os.Mkdir(dir, privateDir)

	// A time ahead of the clock keeps the folder young on a slow machine.
	ahead := time.Now().Add(time.Hour)
	err = errors.Join(err, os.Chtimes(dir, ahead, ahead))
	young := provider.DiscardLost("one")
	_, statErr := os.Stat(dir)

	if errors.Join(err, statErr) != nil || !errors.Is(young, os.ErrNotExist) {
		t.Fatalf("young: %v, %v, %v", young, err, statErr)
	}

	old := time.Now().Add(-2 * recordGrace)
	err = errors.Join(os.Chtimes(dir, old, old), provider.DiscardLost("one"))
	_, statErr = os.Stat(dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("old: %v, %v", err, statErr)
	}
}

// acceptStop answers one request as a supervisor does, then ends.
func acceptStop(listener *net.UnixListener, end func()) {
	_ = listener.SetDeadline(time.Now().Add(stopLimit))

	conn, err := listener.Accept()
	if err != nil {
		return
	}

	request := make([]byte, control.KeySize+1)
	_, _ = io.ReadFull(conn, request)
	_, _ = conn.Write(request[control.KeySize:])
	_ = conn.Close()

	end()
}

// A VM that ended by itself is the reason.
func TestUnasked(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		why  error
		exit workload.VMExitReason
		want error
	}{
		"VM ended":     {io.EOF, workload.VMStopped, errVMEnded},
		"VM failed":    {io.EOF, workload.VMFailed, errVMFailed},
		"VM destroyed": {io.EOF, workload.VMDestroyed, io.EOF},
		"VM runs":      {io.EOF, "", io.EOF},
	} {
		err := unasked(test.why, workload.VMExit{Status: 0, Reason: test.exit})
		if err.Error() != "the workload ended: "+test.want.Error() {
			t.Errorf("%s: %v", name, err)
		}

		if test.exit == workload.VMFailed &&
			!strings.Contains(err.Error(), "the guest's kernel may have crashed") {
			t.Errorf("%s: missing kernel crash hint: %v", name, err)
		}
	}
}

// A lost workload's log says why it ended, unless someone asked for the end or
// killed the supervisor.
func TestEndReason(t *testing.T) {
	t.Parallel()

	const (
		ended = "the workload ended: "
		line  = "2026/12/24 01:02:03 serve: " + ended
	)

	for name, test := range map[string]struct{ log, want string }{
		"a reason":         {"save: failed\n" + line + "the VM failed\n", ended + "the VM failed"},
		"the newest":       {line + "old\n" + line + "new\n", ended + "new"},
		"a guest's text":   {line + `"the workload ended: x"` + "\n", ended + `"the workload ended: x"`},
		"after a long log": {strings.Repeat("x\n", reasonLog) + line + "late\n", ended + "late"},
		"an asked end":     {"save: failed\nforcing the VM to stop\n", "<nil>"},
		"a kill":           {"", "<nil>"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var provider Provider

			provider.Logs = t.TempDir()
			missing := provider.EndReason("one")
			err := os.WriteFile(
				provider.supervisorLog(provider.Folder("one")), []byte(test.log), privateFile,
			)

			reason := provider.EndReason("one")
			if missing != nil || err != nil || fmt.Sprint(reason) != test.want {
				t.Fatalf("no log: %v, reason: %v, %v", missing, reason, err)
			}
		})
	}
}

// Only a kill removes the folder of an adopted guest. The boot files always go.
func TestAdopt(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		stop func(*guest, context.Context) error
		want error
		kept bool
	}{
		"crash":    {nil, nil, true},
		"kill":     {(*guest).Kill, nil, false},
		"shutdown": {(*guest).Shutdown, workload.ErrUnsaved, true}, // Nothing answers the save.
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, handle, end := adoptedGuest(t)
			err := end(test.stop)

			if !errors.Is(err, test.want) || !handle.exited(stopLimit) {
				t.Fatalf("the guest didn't end: %v", err)
			}

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			_, again := provider.Adopt("one")

			checkBoot(t, provider, false)

			if (statErr == nil) != test.kept || !errors.Is(again, workload.ErrStopped) {
				t.Fatalf("folder: %v, adopt again: %v", statErr, again)
			}
		})
	}
}

// adoptedGuest adopts the workload "one". The returned function ends its
// supervisor: after one call to stop, or as a crash does if stop is nil.
func adoptedGuest(t *testing.T) (
	Provider, *guest, func(stop func(*guest, context.Context) error) error,
) {
	t.Helper()

	provider, end := localFolder(t)

	listener, err := controlSocket(provider.Folder("one"))
	if err != nil || listener == nil {
		t.Fatal(err)

		return provider, new(guest), nil
	}

	t.Cleanup(func() { _ = listener.Close() })

	adopted, err := provider.Adopt("one")
	handle, ok := adopted.(*guest)

	if err != nil || !ok {
		t.Fatal(err)

		return provider, new(guest), nil
	}

	return provider, handle, func(stop func(*guest, context.Context) error) error {
		if stop == nil {
			end()

			return nil
		}

		stopped := make(chan error, 1)
		go func() { stopped <- stop(handle, t.Context()) }()

		acceptStop(listener, end)

		return <-stopped
	}
}

// A deletion that fails says so, and the next one removes the rest.
func TestDeleteReportsFilesLeft(t *testing.T) {
	t.Parallel()

	provider, handle, end := adoptedGuest(t)
	unlock := undeletable(t, handle.dir)

	checkFilesLeft(t, end((*guest).Kill), handle.dir)
	checkFilesLeft(t, handle.Kill(t.Context()), handle.dir)
	unlock()

	old := time.Now().Add(-2 * recordGrace) // As if someone had taken a moment.
	err := errors.Join(os.Chtimes(handle.dir, old, old), provider.DiscardLost("one"))
	_, statErr := os.Stat(handle.dir)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("delete again: %v, folder: %v", err, statErr)
	}

	log := handle.filesLeft(os.ErrPermission) // The log is outside the folder.
	if !errors.Is(log, workload.ErrFilesLeft) || !errors.Is(log, os.ErrPermission) {
		t.Fatalf("log left: %v", log)
	}
}

// controlSocket listens where a supervisor does.
func controlSocket(dir string) (*net.UnixListener, error) {
	address, err := net.ResolveUnixAddr("unix", filepath.Join(dir, "control"))
	if err != nil || address == nil {
		return nil, errors.Join(os.ErrInvalid, err)
	}

	listener, err := net.ListenUnix(address.Net, address)

	return listener, errors.Join(err)
}

// Safety: a run removes what a dead caller left, if that caller wanted nothing of
// its workload. A live caller's folder stays.
func TestRunDiscardsAbandoned(t *testing.T) {
	t.Parallel()

	var refused workload.WorkloadSpec

	refused.Egress = workload.EgressOpen // Its launch fails right after the cleanup.

	for _, remove := range []bool{true, false} {
		provider, end := localFolder(t)
		dir := provider.Folder("one")
		record, err := readBoot(dir)
		record.Client = &Client{Remove: remove}

		err = errors.Join(err, writeBoot(dir, record))
		if err != nil {
			t.Fatal(err)
		}

		_, _ = provider.Run(t.Context(), refused, Client{Remove: true}) // Beside a live one.
		_, live := os.Stat(dir)

		end()

		_, _ = provider.Run(t.Context(), refused, Client{Remove: true}) // After its death.
		_, dead := os.Stat(dir)

		if live != nil || errors.Is(dead, os.ErrNotExist) != remove {
			t.Error(remove, live, dead)
		}
	}
}

func TestLostRemovesDriverFiles(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	dir := provider.Folder("one")
	boot := filepath.Join(dir, bootDir)

	for _, folder := range []string{"ro", "disks", "run"} {
		err := os.Mkdir(filepath.Join(boot, folder), privateDir)
		if err != nil {
			t.Fatal(err)
		}
	}

	listener, err := controlSocket(filepath.Join(boot, "run"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	template := filepath.Join(dir, workDisk)
	link := filepath.Join(boot, "disks", "work")

	err = os.Link(template, link)
	if err != nil {
		t.Fatal(err)
	}

	end()

	lost, err := provider.Lost("one")
	_, bootErr := os.Lstat(boot)
	data, diskErr := os.ReadFile(filepath.Clean(template))

	if !lost || err != nil || !errors.Is(bootErr, os.ErrNotExist) ||
		diskErr != nil || string(data) != originalWork {
		t.Fatalf("lost: %t, %v, boot: %v, work: %q, %v", lost, err, bootErr, data, diskErr)
	}
}
