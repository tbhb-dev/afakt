// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
)

// Each of these is refused before anything reaches a supervisor.
func TestEarlyRefusals(t *testing.T) {
	t.Parallel()

	handle, plan, provider := new(guest), new(boot), new(Provider)

	// Nothing can be made under a device.
	handle.logPath, plan.Socket = "/dev/null/log", "/dev/null/afakt/a/control"
	provider.Sockets = strings.Repeat("x", maxSocketPath)

	_, logErr := handle.openSupervisorLog()
	_, listenErr := plan.listen(nil)
	deep := provider.CheckControlPath()

	if logErr == nil || listenErr == nil || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(logErr, listenErr, deep)
	}
}

// Safety: whatever closes the owner lock leaves it free, even while a process
// that was forked meanwhile still has a copy of the open file.
func TestOwnerLockIsReleased(t *testing.T) {
	t.Parallel()

	for name, use := range map[string]func(Provider, *guest){
		"reap": func(_ Provider, handle *guest) {
			lock, _ := files.TryLock(filepath.Join(handle.dir, ownerLock), files.Exclusive)
			go handle.reap(new(exec.Cmd), handle.dir, lock, nil) // Its supervisor is gone.

			<-handle.done
		},
		"watch": func(_ Provider, handle *guest) {
			go handle.watch(handle.dir, nil)

			<-handle.done
		},
		"start": func(provider Provider, handle *guest) {
			_ = provider.start(t.Context(), handle, new(boot).Spec)
		},
		"lost":    func(provider Provider, _ *guest) { _, _ = provider.Lost("one") },
		"adopt":   func(provider Provider, _ *guest) { _, _ = provider.Adopt("one") },
		"discard": func(provider Provider, _ *guest) { _ = provider.DiscardLost("one") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			end()

			// A folder in place of the record stops each start before its fetch.
			dir := provider.Folder("one")
			record := filepath.Join(dir, "spec")

			err := errors.Join(os.Remove(record), os.Mkdir(record, privateDir))
			if err != nil {
				t.Fatal(err)
			}

			if name == "discard" { // It fails, so that the next round finds the lock's file.
				keepEntries(t, dir)
			}

			checkReleased(t, filepath.Join(dir, ownerLock), func() {
				handle := new(guest)
				handle.dir, handle.done = dir, make(chan struct{})
				handle.keep.Store(true) // Each round finds the folder.

				use(provider, handle)
			})
		})
	}
}

// keepEntries keeps what's in dir from being deleted until the test ends.
func keepEntries(t *testing.T, dir string) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root can delete any file")
	}

	//nolint:gosec // Without the write right, nobody can delete its entries.
	err := os.Chmod(dir, 0o500)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { freeEntries(dir) })
}

// freeEntries ends what [keepEntries] does.
func freeEntries(dir string) {
	_ = os.Chmod(dir, privateDir) //nolint:gosec // A folder needs the execute bit.
}

// checkReleased calls use until 20 calls had their lock file copied while they
// ran. The lock has to be free after each call.
func checkReleased(t *testing.T, path string, use func()) {
	t.Helper()

	var (
		calls  atomic.Int64 // Odd while use runs.
		copies = make(chan int)
	)

	go copyOpen(t.Context(), path, &calls, copies)

	for seen := 0; seen < 20; {
		calls.Add(1)
		use()
		calls.Add(1)

		lock, err := files.TryLock(path, files.Exclusive)
		if err != nil || lock == nil {
			t.Fatalf("the lock isn't free after %d copies: %v", seen, err)

			return // For the nil analyzer.
		}

		_ = lock.Unlock()

		select {
		case copied := <-copies:
			_ = unix.Close(copied)
			seen++
		default:
		}
	}
}

// copyOpen looks for descriptors of the file at path in this process, and copies
// them. It sends each copy that it made during a single call.
func copyOpen(ctx context.Context, path string, calls *atomic.Int64, copies chan<- int) {
	var want unix.Stat_t

	_ = unix.Stat(path, &want)

	for number := 0; ctx.Err() == nil; number = (number + 1) % 64 {
		call := calls.Load()

		copied, ok := copyOf(number, &want)
		if !ok {
			continue
		}

		if call%2 == 1 && calls.Load() == call {
			select {
			case copies <- copied:
				continue
			case <-ctx.Done():
			}
		}

		_ = unix.Close(copied)
	}
}

// copyOf copies a descriptor as a fork does, if it's open on the file want.
func copyOf(number int, want *unix.Stat_t) (int, bool) {
	if !isOpenOn(number, want) {
		return 0, false
	}

	// Close-on-exec, so that no other test's child gets the copy.
	copied, err := unix.FcntlInt(uintptr(number), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return 0, false
	}

	if !isOpenOn(copied, want) { // Another file took the number meanwhile.
		_ = unix.Close(copied)

		return 0, false
	}

	return copied, true
}

func isOpenOn(number int, want *unix.Stat_t) bool {
	var got unix.Stat_t

	return unix.Fstat(number, &got) == nil && got.Dev == want.Dev && got.Ino == want.Ino
}

// failedStart launches a workload whose supervisor runs script, and returns the
// error and the path of the log that the error names. If the image's download has
// to try again on a busy machine, its records come first in that log.
func failedStart(t *testing.T, provider Provider) (string, error) {
	t.Helper()

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	if err == nil {
		t.Fatal("the launch worked")
	}

	_, path, _ := strings.Cut(err.Error(), "its log is ")
	path, _, _ = strings.Cut(path, ": ")

	return path, err
}

// The log of a failed start outlasts the workload's folder, wherever it was, and
// even if the supervisor deleted it, as that of `run --rm` does.
func TestFailedStartKeepsLog(t *testing.T) {
	t.Parallel()

	for name, logs := range map[string]string{
		"folder for logs": t.TempDir(), "workload's folder": "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			script := "echo 'serve: no virtualization' >&2; exec rm -f supervisor.log '" + logs + "'/*.log"
			provider := standInProvider(t, newFixtureRegistry(t), script)
			provider.Logs = logs

			path, err := failedStart(t, provider)
			data, readErr := os.ReadFile(path) //nolint:gosec // The test's own directory.
			info, statErr := os.Stat(path)

			if !errors.Is(err, workload.ErrStopped) || errors.Join(readErr, statErr) != nil ||
				!strings.HasSuffix(string(data), "serve: no virtualization\n") ||
				info.Mode().Perm() != privateFile {
				t.Fatalf("launch: %v, log: %q, %v, %v", err, data, readErr, statErr)
			}

			found, skipped, listErr := provider.List()
			if listErr != nil || len(found)+len(skipped) != 0 {
				t.Fatalf("list: %v, %v, %v", found, skipped, listErr)
			}
		})
	}
}

// Only the newest logs of failed starts stay. A workload's own log isn't one.
func TestFailedStartsKeepFewLogs(t *testing.T) {
	t.Parallel()

	provider := standInProvider(t, newFixtureRegistry(t), "exit 1")
	provider.Logs = t.TempDir()

	own := provider.supervisorLog("running")
	names := append(make([]string, 0, 1+2*failedLogs), own)

	for i := range 2 * failedLogs {
		names = append(names, provider.failedLog(strconv.Itoa(i)))
	}

	for i, name := range names { // The first is the oldest.
		old := time.Now().Add(time.Duration(i-len(names)) * time.Hour)

		err := errors.Join(os.WriteFile(name, nil, privateFile), os.Chtimes(name, old, old))
		if err != nil {
			t.Fatal(err)
		}
	}

	newest, _ := failedStart(t, provider)

	want := append([]string{own, newest}, names[len(names)-failedLogs+1:]...)
	for _, name := range want {
		_, err := os.Stat(name)
		if err != nil {
			t.Error(err)
		}
	}

	left, err := os.ReadDir(provider.Logs)
	if err != nil || len(left) != len(want) {
		t.Fatalf("logs: %v, %v", left, err)
	}
}

// A start that takes too long keeps its log too.
func TestSlowStartKeepsLog(t *testing.T) {
	t.Parallel()

	provider := standInProvider(t, newFixtureRegistry(t), "echo slow >&2; exec sleep 60")
	provider.launch = time.Second

	path, err := failedStart(t, provider)
	data, readErr := os.ReadFile(path) //nolint:gosec // The test's own directory.

	if !errors.Is(err, context.DeadlineExceeded) || readErr != nil ||
		!strings.HasSuffix(string(data), "slow\n") {
		t.Fatalf("launch: %v, log: %q, %v", err, data, readErr)
	}
}

// A failed start says so if its log or its folder defied it.
func TestFailedStartReportsLeftovers(t *testing.T) {
	t.Parallel()

	provider := standInProvider(t, newFixtureRegistry(t),
		"mkdir -p stuck/full && chmod 500 stuck; exit 1")
	provider.Logs = t.TempDir()

	if os.Geteuid() == 0 {
		t.Skip("root can delete any file")
	}

	t.Cleanup(func() {
		stuck, _ := filepath.Glob(filepath.Join(provider.State, "*", "stuck"))
		for _, path := range stuck {
			_ = os.Chmod(path, privateDir) //nolint:gosec // A folder needs the execute bit.
		}
	})

	_, err := failedStart(t, provider)
	folders, globErr := filepath.Glob(filepath.Join(provider.State, "*"))

	if globErr != nil || len(folders) != 1 || !errors.Is(err, workload.ErrStopped) ||
		!errors.Is(err, workload.ErrFilesLeft) ||
		!strings.Contains(err.Error(), folders[0]+" is still there") {
		t.Fatalf("launch: %v, folders: %v", err, folders)
	}

	handle := new(guest)
	handle.log, handle.failedLog = []byte("why"), filepath.Join(provider.State, "none", "log")

	err = handle.failed(workload.ErrStopped)
	if !errors.Is(err, workload.ErrStopped) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("log not kept: %v", err)
	}
}

// The command of a create can end before the first answer of its supervisor. The
// launch has worked all the same, and the workload's folder stays, with the status.
func TestShortCommand(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		script   string
		status   int
		recorded bool
		reason   error
	}{
		"recorded":   {"printf 7 >exited", 7, true, nil},
		"no space":   {fmt.Sprint("exit ", Status(errUnrecorded)), 0, false, nil},
		"unreadable": {"mkdir exited", 0, false, syscall.EISDIR},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkShortCommand(t, test.script, test.status, test.recorded, test.reason)
		})
	}
}

func checkShortCommand(t *testing.T, script string, want int, recorded bool, reason error) {
	t.Helper()

	provider := standInProvider(t, newFixtureRegistry(t), "touch work; "+script)

	var spec workload.WorkloadSpec

	spec.ImageRef, spec.Labels = fixtureImage, map[string]string{idLabel: "short"}

	_, err := provider.Launch(t.Context(), spec)
	status, ended, exitErr := provider.Exited("short")
	failed, globErr := filepath.Glob(filepath.Join(provider.State, "*"+failedEnd))

	_, workErr := os.Stat(filepath.Join(provider.Folder("short"), workDisk))
	record, recordErr := os.Stat(filepath.Join(provider.Folder("short"), "spec"))

	if recordErr != nil || record.Mode().Perm() != privateFile { // It has the control key.
		t.Fatalf("boot record: %v, %v", record, recordErr)
	}

	err = errors.Join(err, globErr, workErr)
	if err != nil || status != want || ended != recorded || !errors.Is(exitErr, reason) ||
		len(failed) != 0 {
		t.Fatalf("status %d, ended %t, %v, logs of failed starts %q: %v",
			status, ended, exitErr, failed, err)
	}
}

// A create that can't write its first files leaves no folder.
//
//nolint:paralleltest // The limits hold for the whole process.
func TestFailedFirstWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}

	for name, limit := range map[string]func(*testing.T) func(){
		"owner lock":  lockedFolders,
		"boot record": fullDisk,
	} {
		t.Run(name, func(t *testing.T) {
			provider := standInProvider(t, newFixtureRegistry(t), "exit 1")

			err := os.Mkdir(provider.State, privateDir)
			if err != nil {
				t.Fatal(err)
			}

			var spec workload.WorkloadSpec

			spec.ImageRef = fixtureImage

			lift := limit(t)
			_, err = provider.Launch(t.Context(), spec)

			lift()

			left, readErr := os.ReadDir(provider.State)
			if err == nil || readErr != nil || len(left) != 0 {
				t.Fatalf("launch: %v, left: %v, %v", err, left, readErr)
			}
		})
	}
}

// lockedFolders lets nobody write in a new folder.
func lockedFolders(*testing.T) func() {
	old := syscall.Umask(0o300)

	return func() { syscall.Umask(old) }
}

// fullDisk stands in for a full disk: a new file can't get any bytes.
func fullDisk(t *testing.T) func() {
	t.Helper()

	var old unix.Rlimit

	signal.Ignore(syscall.SIGXFSZ)

	err := unix.Getrlimit(unix.RLIMIT_FSIZE, &old)
	if err == nil {
		none := old
		none.Cur = 0
		err = unix.Setrlimit(unix.RLIMIT_FSIZE, &none)
	}

	if err != nil {
		t.Fatal(err)
	}

	return func() {
		_ = unix.Setrlimit(unix.RLIMIT_FSIZE, &old)

		signal.Reset(syscall.SIGXFSZ)
	}
}

// Safety: a start fails on a folder that exists, and its files stay the same, also
// once nobody holds its lock.
func TestStartRefusesExistingFolder(t *testing.T) {
	t.Parallel()

	for name, held := range map[string]bool{"a supervisor holds it": true, "nobody does": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			if !held {
				end()
			}

			dir := provider.Folder("one")
			before := contents(t, dir)

			var spec workload.WorkloadSpec

			spec.Labels = map[string]string{idLabel: "one"}
			spec.ImageRef = "alpine@sha256:0" // A start that went on would end here.

			_, err := provider.Launch(t.Context(), spec)
			if !errors.Is(err, os.ErrExist) || !maps.Equal(contents(t, dir), before) {
				t.Fatalf("launch: %v, folder: %v", err, contents(t, dir))
			}
		})
	}
}

// contents returns each name under dir, with what its file holds.
func contents(t *testing.T, dir string) map[string]string {
	t.Helper()

	found := map[string]string{}
	folder := os.DirFS(dir)

	err := fs.WalkDir(folder, ".", func(name string, entry fs.DirEntry, err error) error {
		var data []byte
		if err == nil && !entry.IsDir() {
			data, err = fs.ReadFile(folder, name)
		}

		found[name] = string(data)

		return errors.Join(err)
	})
	if err != nil {
		t.Log(err) // A folder that's gone has no files, and the comparison says so.
	}

	return found
}

// A deletion that fails leaves the log for the reason, and a folder for the next
// deletion, which removes both.
func TestFailedDeletionKeepsLog(t *testing.T) {
	t.Parallel()

	for name, logs := range map[string]string{
		"folder for logs": t.TempDir(), "workload's folder": "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			provider.Logs = logs
			dir := provider.Folder("one")
			log := provider.supervisorLog(dir)
			err := os.WriteFile(log, nil, privateFile)

			// The log can't go in one case, and a file beside it in the other.
			unlock := func() { _ = os.Chmod(logs, privateDir) } //nolint:gosec // As above.
			if logs == "" {
				unlock = undeletable(t, dir)
			} else {
				_ = os.Chmod(logs, 0o500) //nolint:gosec // The owner lists the folder.
			}

			t.Cleanup(unlock)
			end()

			failed := provider.DiscardLost("one")
			_, logErr := os.Stat(log)
			_, dirErr := os.Stat(dir)

			if !errors.Is(failed, os.ErrPermission) || errors.Join(err, logErr, dirErr) != nil {
				t.Fatalf("delete: %v, log: %v, folder: %v", failed, logErr, dirErr)
			}

			unlock()

			old := time.Now().Add(-2 * recordGrace) // As if someone had taken a moment.
			err = errors.Join(os.Chtimes(dir, old, old), provider.DiscardLost("one"))
			_, logErr = os.Stat(log)
			_, dirErr = os.Stat(dir)

			gone := errors.Is(logErr, os.ErrNotExist) && errors.Is(dirErr, os.ErrNotExist)
			if err != nil || !gone {
				t.Fatalf("delete again: %v, log: %v, folder: %v", err, logErr, dirErr)
			}
		})
	}
}

// A launch only knows local workloads, and leaves the other folders alone.
func TestLaunchKind(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	managed := managedProvider(t)

	_, launched := managed.Launch(t.Context(), spec)
	left, err := os.ReadDir(managed.State)

	if !errors.Is(launched, errManagedLaunch) || err != nil || len(left) != 0 {
		t.Errorf("%v, left %v: %v", launched, left, err)
	}
}

// managedStandIn has a claimed start that's due, and a supervisor that runs
// script in its folder.
func managedStandIn(t *testing.T, script string) (Provider, worker.Folder) {
	t.Helper()

	reg := newFixtureRegistry(t)
	provider := standInProvider(t, reg, script)
	provider.Managed, provider.Logs = true, filepath.Join(t.TempDir(), "logs")
	claim := anIntent()
	claim.Image, claim.ImageDigest = publishTools(t, reg)

	err := errors.Join(provider.Intend(claim))

	err = errors.Join(err, provider.Received(onlyStart(t, provider), aReceipt(time.Time{})))
	if err != nil {
		t.Fatal(err)
	}

	return provider, onlyStart(t, provider)
}

// wholeRecords writes the records of a main process that has ended, as a
// supervisor does: each has the start and the boot of the attempt.
const wholeRecords = `A=$(cat attempt); printf %s "$A" > marker
printf '%s,"at":"2026-12-30T00:00:00Z"}' "${A%\}}" > started
printf '%s,"code":0,"at":"2026-12-30T00:00:01Z"}' "${A%\}}" > finished`

// Safety: the files of a workload from the server stay when its supervisor ends
// or fails, and the start ends as a boot that failed.
func TestRunStartKeepsFiles(t *testing.T) {
	t.Parallel()

	for name, script := range map[string]string{
		"a supervisor that ends":  "touch work",
		"a supervisor that fails": "touch work; exit 1",
		"an empty record":         "touch work; echo '{}' > " + finishedRecord,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, start := managedStandIn(t, script)

			err := provider.RunStart(t.Context(), start, free)

			_, workErr := os.Stat(filepath.Join(start.Dir, workDisk))
			cause := storedCause(t, start.Dir)

			if err == nil || workErr != nil || cause != worker.BootFailedReason {
				t.Errorf("launch: %v, files: %v, cause %q", err, workErr, cause)
			}
		})
	}
}

// A launch has worked if the main process ended before the supervisor's first
// answer, with any status, also one of a signal. The supervisor gets exactly what
// the intent and the receipt say.
func TestRunStartEndsAtOnce(t *testing.T) {
	t.Parallel()

	for _, code := range []int{0, 255, workload.KilledStatus} {
		script := strings.ReplaceAll(wholeRecords, `"code":0`, `"code":`+strconv.Itoa(code))
		provider, start := managedStandIn(t, "touch work; "+script)

		err := provider.RunStart(t.Context(), start, free)
		again := provider.RunStart(t.Context(), start, free)
		record, readErr := readBoot(start.Dir)
		got := onlyStart(t, provider)

		if errors.Join(err, again, readErr) != nil || got.ExitCode == nil ||
			*got.ExitCode != code || got.Cause != nil {
			t.Fatalf("launch: %v, %v, %v, %+v", err, again, readErr, got)
		}

		checkBootRecord(t, record)
	}
}

// checkBootRecord wants what the intent and the receipt of managedStandIn say.
func checkBootRecord(t *testing.T, record boot) {
	t.Helper()

	spec := record.Spec
	want := workload.Resources{
		VCPUs: 1, MemoryBytes: 1 << 30,
		Disks: workload.DiskSizes{
			Workspace: workload.MinDiskSize, Scratch: workload.MinDiskSize,
		},
	}

	if !record.Managed || record.Client == nil || !spec.Streams.Input || spec.ImageCommand ||
		!slices.Equal(spec.Command, []string{"make"}) || spec.Resources != want ||
		spec.Labels[idLabel] != profileOwner || !strings.Contains(spec.ImageRef, "@sha256:") {
		t.Errorf("boot record %+v", record)
	}
}

// Safety: without the record of the attempt on the disk, nothing boots.
func TestRunStartWithoutRecord(t *testing.T) {
	t.Parallel()

	for _, step := range steps() {
		provider, start := managedStandIn(t, "touch booted")
		provider.records = failingDisk(attemptRecord, step).writer()

		err := provider.RunStart(t.Context(), start, free)

		_, booted := os.Stat(filepath.Join(start.Dir, "booted"))
		if err == nil || !errors.Is(booted, os.ErrNotExist) {
			t.Errorf("%s: %v, %v", step, err, booted)
		}
	}
}
