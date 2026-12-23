// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package boottest_test boots the published guest with a real Cloud Hypervisor.
package boottest_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/cloudhypervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	bootLimit = time.Minute

	memory      = 1 << 30
	scratchSize = 1 << 29
	workSize    = 1 << 28
)

// input reads a setting that names a path. A missing one fails the test.
func input(t *testing.T, name string) string {
	t.Helper()

	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("set %s", name)
	}

	path, err := filepath.Abs(value)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func copyFile(t *testing.T, source, dest string) {
	t.Helper()

	data, err := os.ReadFile(source) //nolint:gosec // The published guest, as given.
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The test's own folder.
	err = os.WriteFile(dest, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func sparse(t *testing.T, path string, size int64) {
	t.Helper()

	err := os.WriteFile(path, nil, 0o600) //nolint:gosec // The test's own folder.
	if err == nil {
		err = os.Truncate(path, size)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// machine copies the published files into dir and makes fresh disks there.
func machine(t *testing.T, dir string) workload.Machine {
	t.Helper()

	published := input(t, "AFAKT_VM_BASE")
	for _, name := range []string{"kernel", "initrd", "base"} {
		copyFile(t, filepath.Join(published, name), filepath.Join(dir, name))
	}

	base := filepath.Join(dir, "base")
	scratch, work := filepath.Join(dir, "scratch"), filepath.Join(dir, "workspace")
	sparse(t, scratch, scratchSize)
	sparse(t, work, workSize)

	//nolint:gosec // A file in the test's own folder.
	output, err := exec.CommandContext(t.Context(), "/usr/sbin/mkfs.ext4", "-qF", work).
		CombinedOutput()
	if err != nil {
		t.Fatalf("mkfs.ext4: %s: %v", output, err)
	}

	info, err := os.Stat(base) //nolint:gosec // The test's own folder.
	if err != nil || info == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("measure the base disk: ", err))
	}

	return workload.Machine{
		Kernel: filepath.Join(dir, "kernel"), Initrd: filepath.Join(dir, "initrd"),
		CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d",
			info.Size(), scratchSize, workSize),
		VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort,
		Disks: []workload.Disk{
			{Name: "base", Path: base, ReadOnly: true},
			{Name: "scratch", Path: scratch, ReadOnly: false},
			{Name: "work", Path: work, ReadOnly: false},
		},
	}
}

// testDir has a short path, because Unix socket paths are limited.
func testDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "ch-boot") //nolint:usetesting // t.TempDir is too long.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

func noSockets(t *testing.T, dir string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk: %w", err)
		}

		if entry.Type()&fs.ModeSocket != 0 {
			t.Errorf("socket left: %s", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

//nolint:paralleltest // It logs times, so it runs alone.
func TestBootRunAndShutdown(t *testing.T) {
	layout := input(t, "AFAKT_OCI")
	dir := testDir(t)
	driver := cloudhypervisor.New(
		input(t, "AFAKT_CLOUD_HYPERVISOR"), input(t, "AFAKT_LAUNCHER"), dir,
	)
	booted := machine(t, dir)
	began := time.Now()

	running, err := driver.Start(t.Context(), booted)
	if err != nil || running == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
		defer cancel()

		_ = running.Destroy(ctx)
	})

	// The console says why a guest failed.
	t.Cleanup(func() {
		if t.Failed() {
			data, _ := os.ReadFile(filepath.Join(dir, "console")) //nolint:gosec // Ours.
			t.Logf("console:\n%s", data)
		}
	})

	connected := connect(t, running.Guest(), layout)

	t.Logf("start to the guest's first answer: %v", time.Since(began))
	began = time.Now()

	release := connected.run(t, "uname", "-r")
	if !strings.HasSuffix(release, "-afakt-virtio-amd64") {
		t.Fatalf("uname -r = %q", release)
	}

	t.Logf("image and command: %v, guest kernel %s", time.Since(began), release)
	began = time.Now()

	err = connected.shutdown()
	if err != nil {
		t.Fatal(err)
	}

	select {
	case exit := <-running.Exited():
		want := workload.VMExit{Status: 0, Reason: workload.VMStopped}
		if exit != want {
			t.Fatalf("exit = %+v", exit)
		}
	case <-time.After(bootLimit):
		t.Fatal("the VM didn't end")
	}

	t.Logf("shutdown to the VM's end: %v", time.Since(began))
	noSockets(t, dir)
}
