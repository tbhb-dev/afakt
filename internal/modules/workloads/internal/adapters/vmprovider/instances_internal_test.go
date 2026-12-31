// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// A VM that ended by itself is the reason.
func TestUnasked(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		why  error
		exit workloads.VMExitReason
		want error
	}{
		"VM ended":     {io.EOF, workloads.VMStopped, errVMEnded},
		"VM failed":    {io.EOF, workloads.VMFailed, errVMFailed},
		"VM destroyed": {io.EOF, workloads.VMDestroyed, io.EOF},
		"VM runs":      {io.EOF, "", io.EOF},
	} {
		err := unasked(test.why, workloads.VMExit{Status: 0, Reason: test.exit})
		if err.Error() != "the workload ended: "+test.want.Error() {
			t.Errorf("%s: %v", name, err)
		}

		if test.exit == workloads.VMFailed &&
			!strings.Contains(err.Error(), "the guest's kernel may have crashed") {
			t.Errorf("%s: missing kernel crash hint: %v", name, err)
		}
	}
}

// snapshot is the name and content of each file in folder.
func snapshot(t *testing.T, folder string) map[string]string {
	t.Helper()

	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]string{}

	for _, entry := range entries {
		data, _ := fs.ReadFile(os.DirFS(folder), entry.Name()) // A link loop has none.
		found[entry.Name()] = string(data)
	}

	return found
}

func writeLock(t *testing.T, provider Provider, name, workloadID string) {
	t.Helper()

	err := os.WriteFile(provider.workerLock(name), []byte(workloadID), privateFile)
	if err != nil {
		t.Fatal(err)
	}
}

// holdLock takes the place of a supervisor, and returns what ends it.
func holdLock(t *testing.T, provider Provider, name string) func() error {
	t.Helper()

	lock, err := files.TryLock(provider.workerLock(name), files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	return lock.Unlock
}

// Safety: a look finds the held locks under every name, keeps none of them, and creates
// and deletes no file. A lock without a holder blocks nothing.
func TestHeldSlots(t *testing.T) {
	t.Parallel()

	var provider Provider

	provider.State = t.TempDir()

	writeLock(t, provider, "old", "first")
	writeLock(t, provider, "free", "gone")
	writeLock(t, provider, "alpha", "second")

	err := os.WriteFile(filepath.Join(provider.State, "worker.lock"), nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	old, alpha := holdLock(t, provider, "old"), holdLock(t, provider, "alpha")
	before := snapshot(t, provider.State)

	held, err := provider.HeldSlots()
	if err != nil || !slices.Equal(held, []string{"second", "first"}) ||
		!maps.Equal(before, snapshot(t, provider.State)) {
		t.Fatalf("held %q, %v, files %v", held, err, snapshot(t, provider.State))
	}

	err = errors.Join(old(), alpha())
	if err != nil {
		t.Fatal(err)
	}

	held, err = provider.HeldSlots()
	if err != nil || len(held) != 0 {
		t.Fatalf("after they're free: %q, %v", held, err)
	}

	// The look let go of each lock.
	_ = holdLock(t, provider, "free")()
}

// Safety: a lock or a folder that can't be tried is an error, so it never counts as free.
func TestHeldSlotsUnread(t *testing.T) {
	t.Parallel()

	var provider Provider

	provider.State = t.TempDir()
	loop, nowhere := provider.workerLock("loop"), provider.workerLock("nowhere")

	err := errors.Join(os.Symlink(loop, loop), os.Symlink(nowhere+"-gone", nowhere))
	if err != nil {
		t.Fatal(err)
	}

	writeLock(t, provider, "old", "first")
	release := holdLock(t, provider, "old")

	defer func() { _ = release() }()

	held, err := provider.HeldSlots()
	if err == nil || !strings.Contains(err.Error(), ".worker-loop") ||
		!strings.Contains(err.Error(), ".worker-nowhere") ||
		!slices.Equal(held, []string{"first"}) {
		t.Fatalf("held %q, %v", held, err)
	}

	provider.State = provider.workerLock("old") // A file, not a folder.

	held, err = provider.HeldSlots()
	if err == nil || len(held) != 0 {
		t.Fatalf("a file as the folder: %q, %v", held, err)
	}
}

// Safety: a look at the slot never makes a launch lose it, and a slot that a supervisor
// holds is refused.
func TestLockPastReaders(t *testing.T) {
	t.Parallel()

	var provider Provider

	provider.State = t.TempDir()
	path := provider.workerLock("alpha")

	writeLock(t, provider, "alpha", "")

	reader, err := files.TryLock(path, files.Shared)
	if err != nil || reader == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	let := make(chan error, 1)

	go func() {
		// The reader lets go only after the launch has met its lock.
		time.Sleep(3 * retryDelay)

		let <- reader.Unlock()
	}()

	lock, err := lockPastReaders(path)
	if err != nil || lock == nil || <-let != nil {
		t.Fatalf("past a reader: %v", err)

		return // For the nil analyzer.
	}

	_, err = lockPastReaders(path)
	if !errors.Is(err, files.ErrLocked) {
		t.Errorf("past a holder: %v", err)
	}

	err = lock.Unlock()
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: a virtual machine counts as gone only once nobody holds the lock, its
// supervisor's process has ended and its boot files are deleted.
func TestGone(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	boot := filepath.Join(dir, bootDir)

	err := os.MkdirAll(filepath.Join(boot, "run"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	isGone := func() bool { return onlyInstance(t, provider).Gone }

	release := holdOwner(t, dir)

	err = provider.Clean(dir)
	_, stat := os.Stat(boot)

	if !errors.Is(err, files.ErrLocked) || stat != nil || isGone() {
		t.Fatalf("under a supervisor: %v, %v", err, stat)
	}

	release()

	if isGone() {
		t.Fatal("gone with its boot files still there")
	}

	err = provider.Clean(dir)
	if err != nil || !isGone() {
		t.Fatalf("after the cleanup: %v", err)
	}
}

// A folder whose supervisor's process still runs isn't gone, and a record of the
// process that a crash damaged doesn't keep it for good.
func TestGoneProcess(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	isGone := func() bool { return onlyInstance(t, provider).Gone }

	err := recordProcess(dir, os.Getpid()) // A process that still runs.
	if err != nil || isGone() {
		t.Fatalf("with its supervisor's process: %v", err)
	}

	for _, ended := range []string{"", "?", "999999999 1 boot", "1 1 boot"} {
		write(t, dir, processRecord, ended)

		if !isGone() {
			t.Errorf("not gone with the process record %q", ended)
		}
	}
}

// Safety: the server's last word goes only into the folder of its instance.
func TestAnswered(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	managedFolder(t, provider, profileOwner)

	instance := provider.Instances(t.Context()).Instances[0]
	other := instance
	other.Reservation++

	var nowhere workloads.Folder

	nowhere.Dir = provider.State
	wrong := provider.Answered(other, domain.EndedAnswer)
	missing := provider.Answered(nowhere, domain.EndedAnswer)
	before := provider.Instances(t.Context()).Instances[0].Answer

	err := provider.Answered(instance, domain.EndedAnswer)
	after := provider.Instances(t.Context()).Instances[0].Answer

	if !errors.Is(wrong, errOtherInstance) || !errors.Is(missing, errOtherInstance) || before != "" ||
		err != nil || after != domain.EndedAnswer {
		t.Errorf("%v, %v, %q, then %v, %q", wrong, missing, before, err, after)
	}
}

// holdOwner holds a folder's lock as its supervisor does, and returns what releases it.
func holdOwner(t *testing.T, dir string) func() {
	t.Helper()

	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	release := func() { _ = lock.Unlock() }
	t.Cleanup(release)

	return release
}
