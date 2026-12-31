// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// filledFolder is the folder of a workload with a disk, a log and a control socket.
func filledFolder(t *testing.T, provider Provider) string {
	t.Helper()

	dir := managedFolder(t, provider, profileOwner)
	write(t, dir, "disk", "data")

	err := errors.Join(
		os.MkdirAll(provider.Logs, privateDir),
		os.MkdirAll(filepath.Dir(provider.controlSocket(dir)), privateDir),
	)
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Dir(provider.controlSocket(dir)), "control", "")
	write(t, provider.Logs, filepath.Base(dir)+".log", "")
	write(t, provider.Logs, filepath.Base(dir)+".failed.log", "")

	return dir
}

func deletingProvider(t *testing.T) Provider {
	t.Helper()

	provider := managedProvider(t)
	provider.Logs, provider.Sockets = t.TempDir(), t.TempDir()

	return provider
}

// modes are those of a folder that keeps its files, and of one that lets them go,
// in that order.
func modes() (fs.FileMode, fs.FileMode) { return 0o500, 0o700 }

var errLongReason = errors.New(strings.Repeat("é", workloads.MaxLeftPath) + "\xff")

func there(path string) bool {
	_, err := os.Lstat(path)

	return err == nil
}

// Every file of the workload goes, except the log of a failed boot. A workload
// without files is no error.
func TestDelete(t *testing.T) {
	t.Parallel()

	provider := deletingProvider(t)
	dir := filledFolder(t, provider)

	for range 2 {
		left, err := provider.Delete(t.Context(), profileOwner)
		if left != nil || err != nil {
			t.Fatalf("left %+v, %v", left, err)
		}
	}

	log := filepath.Join(provider.Logs, filepath.Base(dir)+".log")
	for _, path := range []string{dir, filepath.Dir(provider.controlSocket(dir)), log} {
		if there(path) {
			t.Errorf("%s is still there", path)
		}
	}

	if !there(filepath.Join(provider.Logs, filepath.Base(dir)+".failed.log")) {
		t.Error("the log of the failed boot went")
	}
}

// Safety: nothing goes while the workload's virtual machine isn't proven gone,
// because a supervisor holds the folder or its process still runs.
func TestDeleteWhileItRuns(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]func(t *testing.T, dir string){
		"a supervisor holds the folder": hold,
		"its process runs": func(t *testing.T, dir string) {
			t.Helper()

			err := recordProcess(dir, os.Getpid())
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider := deletingProvider(t)
			dir := filledFolder(t, provider)
			run(t, dir)

			left, err := provider.Delete(t.Context(), profileOwner)
			if left != nil || !errors.Is(err, errStillRuns) || !there(filepath.Join(dir, "disk")) {
				t.Errorf(
					"left %+v, %v, disk there: %v",
					left,
					err,
					there(filepath.Join(dir, "disk")),
				)
			}
		})
	}
}

// lockFolder makes a folder with a file that can't be removed.
func lockFolder(t *testing.T, dir string) {
	t.Helper()

	closed, _ := modes()

	err := os.Mkdir(dir, privateDir)
	if err != nil {
		t.Fatal(err)
	}

	write(t, dir, "file", "")

	err = os.Chmod(dir, closed)
	if err != nil {
		t.Fatal(err)
	}
}

// A file that can't be removed is named, no listing reads what's left, and the
// next try removes it.
func TestDeleteLeavesFiles(t *testing.T) {
	_, opened := modes()

	t.Parallel()

	if os.Geteuid() <= 0 {
		t.Skip("this needs a user whom a folder's permissions bind")
	}

	provider := deletingProvider(t)
	dir := filledFolder(t, provider)
	moved := filepath.Join(provider.State, deletedFolder+filepath.Base(dir))
	locked := filepath.Join(moved, "locked")

	lockFolder(t, filepath.Join(dir, "locked"))
	t.Cleanup(func() { _ = os.Chmod(locked, opened) })

	left, err := provider.Delete(t.Context(), profileOwner)
	if err != nil || left == nil || left.Path != moved ||
		!strings.Contains(left.Reason, filepath.Join(locked, "file")) {
		t.Fatalf("left %+v, %v", left, err)
	}

	checkUnlisted(t, provider)

	err = os.Chmod(locked, opened)
	if err != nil {
		t.Fatal(err)
	}

	left, err = provider.Delete(t.Context(), profileOwner)
	if left != nil || err != nil || there(moved) {
		t.Errorf("the next try left %+v, %v", left, err)
	}
}

func checkUnlisted(t *testing.T, provider Provider) {
	t.Helper()

	found := provider.Instances(t.Context())
	if len(found.Instances) != 0 || len(found.Unread) != 0 {
		t.Errorf("a half removed folder is listed: %+v", found)
	}
}

// holdSocket puts a folder that isn't empty in the socket's place, which stays,
// also for root.
func holdSocket(t *testing.T, socket string) {
	t.Helper()

	err := errors.Join(os.Remove(socket), os.Mkdir(socket, privateDir))
	if err != nil {
		t.Fatal(err)
	}

	write(t, socket, "kept", "")
}

// A control socket that can't be removed is named, and the files aren't taken
// for gone. The next try removes them.
func TestDeleteLeavesSocket(t *testing.T) {
	t.Parallel()

	provider := deletingProvider(t)
	dir := filledFolder(t, provider)
	socket := provider.controlSocket(dir)
	holdSocket(t, socket)

	left, err := provider.Delete(t.Context(), profileOwner)
	if err != nil || left == nil || left.Path != socket || left.Reason == "" {
		t.Fatalf("left %+v, %v", left, err)
	}

	err = os.Remove(filepath.Join(socket, "kept"))
	if err != nil {
		t.Fatal(err)
	}

	left, err = provider.Delete(t.Context(), profileOwner)
	moved := filepath.Join(provider.State, deletedFolder+filepath.Base(dir))

	if left != nil || err != nil || there(moved) || there(filepath.Dir(socket)) {
		t.Errorf("the next try left %+v, %v", left, err)
	}
}

// What a message has of files left stays within its limits, and whole.
func TestFilesLeftFits(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("é", workloads.MaxLeftPath)
	got := filesLeft(long, errLongReason)

	if len(got.Path) > workloads.MaxLeftPath || len(got.Reason) > workloads.MaxLeftReason ||
		!strings.HasSuffix(got.Path, "é") || !strings.HasSuffix(got.Reason, "é") {
		t.Errorf("path of %d bytes, reason of %d", len(got.Path), len(got.Reason))
	}
}
