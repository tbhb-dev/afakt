// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Share the stand-in supervisor.

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// failedStart launches a workload whose supervisor runs script, and returns the
// error and the path of the log that the error names.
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
				string(data) != "serve: no virtualization\n" || info.Mode().Perm() != privateFile {
				t.Fatalf("launch: %v, log: %q, %v, %v", err, data, readErr, statErr)
			}

			found, skipped, listErr := provider.List()
			_, stranded, runErr := provider.Running()

			if errors.Join(listErr, runErr) != nil || len(found)+len(skipped)+len(stranded) != 0 {
				t.Fatalf("list: %v, %v, %v", found, skipped, stranded)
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

	if !errors.Is(err, context.DeadlineExceeded) || readErr != nil || string(data) != "slow\n" {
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

// A launch that fails on a folder that isn't its own leaves everything in it.
func TestFailedStartKeepsOthersFolder(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(dir string, end func()) error{
		"another process holds the lock": func(string, func()) error { return nil },
		"no lock file yet": func(dir string, _ func()) error {
			//nolint:gosec // The folder can't be written to.
			return errors.Join(os.Remove(filepath.Join(dir, ownerLock)), os.Chmod(dir, 0o500))
		},
		"lost": func(dir string, end func()) error {
			end()

			return os.WriteFile(filepath.Join(dir, lostRecord), nil, privateFile)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, end := localFolder(t)
			dir := provider.Folder("one")
			changed := change(dir, end)

			var spec workload.WorkloadSpec

			spec.Labels = map[string]string{idLabel: "one"}
			spec.ImageRef = fixtureImage // Unlike the record in the folder.

			_, err := provider.Launch(t.Context(), spec)
			_, statErr := os.Stat(filepath.Join(dir, workDisk))
			_ = os.Chmod(dir, privateDir) //nolint:gosec // A folder needs the execute bit.

			if err == nil && os.Geteuid() != 0 || errors.Join(changed, statErr) != nil {
				t.Fatalf("launch: %v, %v, disk: %v", err, changed, statErr)
			}
		})
	}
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
