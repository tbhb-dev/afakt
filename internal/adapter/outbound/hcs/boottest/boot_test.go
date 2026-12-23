// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

// Package boottest_test boots the guest for Hyper-V through the hcs driver. Run
// it by hand, as an account in Hyper-V Administrators, with AFAKT_VM_BASE set to
// a folder with the unpacked hyperv-amd64 VM archive and an empty ext4 image,
// workspace.ext4. It fails without them, and never skips.
package boottest_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/adapter/outbound/cow"
	"go.tbhb.dev/afakt/internal/adapter/outbound/hcs"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	bootLimit = time.Minute

	memory      = 2 << 30
	scratchSize = 2 << 30
	guestPort   = 29173 // The port that the published guest dials.
)

// connect waits for the guest to dial in and answer its first call.
func connect(t *testing.T, listener net.Listener) rpc.Session {
	t.Helper()

	// The listener has no deadline, so closing it is what ends the wait.
	timer := time.AfterFunc(bootLimit, func() { _ = listener.Close() })
	defer timer.Stop()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("the guest didn't connect: %v", err)
	}

	session, err := rpc.New(conn, false)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	var empty rpc.Request

	health, err := session.Call("Health", empty, bootLimit)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = health.Close() }()

	frame, err := rpc.Read(health)
	if err != nil || frame.Kind != "done" {
		t.Fatalf("health: %s: %s: %v", frame.Kind, frame.Data, err)
	}

	return session
}

// machine copies the published files into a new folder, and makes the disks.
func machine(t *testing.T) workload.Machine {
	t.Helper()

	inputs := os.Getenv("AFAKT_VM_BASE")
	if inputs == "" {
		t.Fatal("set AFAKT_VM_BASE")
	}

	dir := t.TempDir()
	files := map[string]string{
		"kernel": "kernel", "initrd": "initrd", "base": "base.vhd", "workspace.ext4": "work.vhd",
	}

	for source, name := range files {
		err := cow.Clone(t.Context(), filepath.Join(inputs, source), filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
	}

	scratch := filepath.Join(dir, "scratch.vhd")

	err := os.WriteFile(scratch, nil, 0o600)
	if err == nil {
		err = os.Truncate(scratch, scratchSize)
	}

	if err != nil {
		t.Fatal(err)
	}

	var args strings.Builder

	args.WriteString("panic=1")

	disks := []workload.Disk{
		{Name: "base", Path: filepath.Join(dir, "base.vhd"), ReadOnly: true},
		{Name: "scratch", Path: scratch, ReadOnly: false},
		{Name: "work", Path: filepath.Join(dir, "work.vhd"), ReadOnly: false},
	}

	for _, disk := range disks {
		info, err := os.Stat(disk.Path)
		if err != nil || info == nil {
			// A panic, because nilaway doesn't know that t.Fatal ends the test.
			panic(fmt.Sprint("measure a disk: ", err))
		}

		fmt.Fprintf(&args, " afakt.%s=%d", disk.Name, info.Size())

		err = hcs.AddFooter(disk.Path)
		if err != nil {
			t.Fatal(err)
		}
	}

	return workload.Machine{
		Kernel: filepath.Join(dir, "kernel"), Initrd: filepath.Join(dir, "initrd"),
		CommandLine: args.String(), VCPUs: 2, MemoryBytes: memory,
		GuestPort: guestPort, Disks: disks,
	}
}

// access is the access list of the file at path.
func access(t *testing.T, path string) string {
	t.Helper()

	descriptor, err := windows.GetNamedSecurityInfo(
		path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil || descriptor == nil {
		t.Fatalf("read the access list: %v", err)

		return "" // nilaway doesn't know that Fatalf stops.
	}

	return descriptor.String()
}

// start boots spec. After the test it destroys the VM, checks that the VM's
// account lost its files, and logs the console of a failed test.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func start(t *testing.T, spec workload.Machine) (port.VM, func() string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "console")

	console, err := os.Create(path) //nolint:gosec // The test's own folder.
	if err != nil {
		t.Fatal(err)
	}

	read := func() string {
		data, _ := os.ReadFile(path) //nolint:gosec // The test's own file.

		return string(data)
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("console:\n%s", read())
		}

		_ = console.Close()
	})

	driver := hcs.Driver{Console: console}
	began := time.Now()

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		panic(fmt.Sprint("start: ", err))
	}

	t.Logf("start: %v", time.Since(began))
	t.Logf("the kernel's access list while the VM runs: %s", access(t, spec.Kernel))
	t.Cleanup(func() {
		destroy(t, running)

		// S-1-5-83 is the authority of the accounts of VMs.
		list := access(t, spec.Kernel)
		t.Logf("the kernel's access list after the VM's end: %s", list)

		if strings.Contains(list, "S-1-5-83-") {
			t.Errorf("the VM's account kept its right: %s", list)
		}
	})

	return running, read
}

// boot starts a VM and waits for its guest.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func boot(t *testing.T) (port.VM, rpc.Session) {
	t.Helper()

	began := time.Now()
	running, console := start(t, machine(t))
	connected := connect(t, running.Guest())

	t.Logf("start to the guest's first answer: %v", time.Since(began))

	if !strings.Contains(console(), "Linux version") {
		t.Errorf("the console lacks the kernel's first line: %q", console())
	}

	return running, connected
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
			t.Errorf("exit = %+v, want %+v", exit, want)
		}
	case <-time.After(bootLimit):
		t.Fatal("the VM didn't end")
	}

	_, err := running.Guest().Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("accept after the VM's end: %v", err)
	}
}

//nolint:paralleltest // It logs times, so it runs alone.
func TestBootAndShutdown(t *testing.T) {
	running, connected := boot(t)
	began := time.Now()

	err := connected.Shutdown(rpc.SaveLimit)
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	t.Logf("shutdown to the VM's end: %v", time.Since(began))
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestDestroy(t *testing.T) {
	running, _ := boot(t)
	began := time.Now()

	destroy(t, running)
	t.Logf("destroy: %v", time.Since(began))
	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMDestroyed})
}

// A guest that expects another size of a disk stops its init, so the kernel
// panics, and resets the VM a second later.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestFailedVM(t *testing.T) {
	spec := machine(t)
	spec.CommandLine += " afakt.work=1"

	running, console := start(t, spec)
	began := time.Now()

	// The status is the service's HRESULT for an unexpected exit.
	ends(t, running, workload.VMExit{Status: -1070137082, Reason: workload.VMFailed})
	t.Logf("start to the failed VM's end: %v", time.Since(began))

	if !strings.Contains(console(), "Kernel panic") {
		t.Errorf("the console lacks the panic: %q", console())
	}
}
