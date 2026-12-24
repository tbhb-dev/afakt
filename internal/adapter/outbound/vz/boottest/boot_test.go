// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// Package boottest_test boots the published guest through the vz driver. Run it
// with images/vm-base/driver-test.sh.
package boottest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vz"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	bootLimit   = time.Minute
	refusalWait = 20 * time.Second

	memory      = 2 << 30
	scratchSize = 2 << 30
)

// machine describes a VM with fresh disks over the published files in inputs.
func machine(t *testing.T, inputs string) workload.Machine {
	t.Helper()

	dir := t.TempDir()
	base := filepath.Join(inputs, "base")
	scratch, work := filepath.Join(dir, "scratch"), filepath.Join(dir, "workspace")

	err := unix.Clonefile(filepath.Join(inputs, "workspace.ext4"), work, 0)
	if err == nil {
		err = os.WriteFile(scratch, nil, 0o600)
	}

	if err == nil {
		err = os.Truncate(scratch, scratchSize)
	}

	if err != nil {
		t.Fatal(err)
	}

	args := "panic=1"
	disks := []workload.Disk{
		{Name: "base", Path: base, ReadOnly: true},
		{Name: "scratch", Path: scratch, ReadOnly: false},
		{Name: "work", Path: work, ReadOnly: false},
	}

	for _, disk := range disks {
		info, err := os.Stat(disk.Path)
		if err != nil || info == nil {
			// A panic, because nilaway doesn't know that t.Fatal ends the test.
			panic(fmt.Sprint("measure a disk: ", err))
		}

		args += fmt.Sprintf(" afakt.%s=%d", disk.Name, info.Size())
	}

	return workload.Machine{
		Kernel: filepath.Join(inputs, "kernel"), Initrd: filepath.Join(inputs, "initrd"),
		CommandLine: args, VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort, Disks: disks,
	}
}

func inputs(t *testing.T) string {
	t.Helper()

	folder := os.Getenv("AFAKT_VZ_TEST")
	if folder == "" {
		t.Fatal("run images/vm-base/driver-test.sh, which sets AFAKT_VZ_TEST")
	}

	return folder
}

// start boots a VM and waits for its guest. It destroys the VM after the test.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func start(t *testing.T) (port.VM, guest, workload.Machine) {
	t.Helper()

	spec := machine(t, inputs(t))
	began := time.Now()

	var driver vz.Driver

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() { destroy(t, running) })

	connected := connect(t, running.Guest())

	t.Logf("start to the guest's first answer: %v", time.Since(began))

	return running, connected, spec
}

func destroy(t *testing.T, running port.VM) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()

	err := running.Destroy(ctx)
	if err != nil {
		t.Errorf("destroy: %v", err)
	}
}

// ends checks how the VM ended and that its guest port closed.
func ends(t *testing.T, running port.VM, want workload.VMExit) {
	t.Helper()

	select {
	case exit := <-running.Exited():
		if exit != want {
			t.Fatalf("exit = %+v, want %+v", exit, want)
		}
	case <-time.After(bootLimit):
		t.Fatal("the VM didn't end")
	}

	_, err := running.Guest().Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("accept after the VM's end: %v", err)
	}
}

//nolint:paralleltest // It logs times, so it runs alone.
func TestBootAndShutdown(t *testing.T) {
	running, connected, _ := start(t)
	began := time.Now()

	err := connected.shutdown()
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	t.Logf("shutdown to the VM's end: %v", time.Since(began))
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestDestroy(t *testing.T) {
	running, _, _ := start(t)
	began := time.Now()

	destroy(t, running)
	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMDestroyed})
	t.Logf("destroy to the VM's end: %v", time.Since(began))
}

// Nobody has told this guest that its scratch disk is empty, so it looks for data
// itself, and stops before it formats a disk that has some.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestScratchWithData(t *testing.T) {
	spec := machine(t, inputs(t))

	const last = scratchSize - 1<<19

	disk, err := os.OpenFile(spec.Disks[1].Path, os.O_RDWR, 0)
	if err != nil || disk == nil {
		panic(fmt.Sprint("open the scratch disk: ", err))
	}

	defer func() { _ = disk.Close() }()

	_, err = disk.WriteAt([]byte("x"), last)
	if err != nil {
		t.Fatal(err)
	}

	var driver vz.Driver

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() { destroy(t, running) })

	// The VM restarts whenever its init fails, so it never ends by itself. An
	// ordinary guest dials in within a second, or a few on a busy Mac.
	time.AfterFunc(refusalWait, func() { _ = running.Guest().Close() })

	conn, err := running.Guest().Accept()
	if err == nil {
		_ = conn.Close()

		t.Error("the guest started")
	}

	// mkfs.ext4 writes the superblock into the first blocks.
	first, late := make([]byte, 1<<20), make([]byte, 1)
	_, firstErr := disk.ReadAt(first, 0)
	_, lateErr := disk.ReadAt(late, last)

	if errors.Join(firstErr, lateErr) != nil || late[0] != 'x' ||
		!bytes.Equal(first, make([]byte, len(first))) {
		t.Errorf("the guest changed the disk: %v, %v", firstErr, lateErr)
	}
}

// hypervisor finds the process in which macOS runs the VM that holds disk. Other
// VMs on this Mac don't hold it.
func hypervisor(t *testing.T, disk string) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), bootLimit)
	defer cancel()

	//nolint:gosec // A file in the test's own folder.
	holders, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-t", "--", disk).Output()
	if err != nil {
		t.Fatalf("lsof: %v", err)
	}

	var found []int

	for _, field := range strings.Fields(string(holders)) {
		//nolint:gosec // A PID from lsof.
		name, err := exec.CommandContext(ctx, "/bin/ps", "-o", "comm=", "-p", field).Output()
		if err != nil || !strings.Contains(string(name), "com.apple.Virtualization.VirtualMachine") {
			continue
		}

		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatal(err)
		}

		found = append(found, pid)
	}

	if len(found) != 1 {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprintf("the processes that run the VM: %v, its disk: %q", found, holders))
	}

	return found[0]
}

// A VM fails when the process that macOS runs it in dies.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestFailedVM(t *testing.T) {
	running, _, spec := start(t)
	pid := hypervisor(t, spec.Disks[1].Path)
	began := time.Now()

	err := unix.Kill(pid, unix.SIGKILL)
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: -1, Reason: workload.VMFailed})
	t.Logf("kill to the VM's end: %v", time.Since(began))
	destroy(t, running)
}
