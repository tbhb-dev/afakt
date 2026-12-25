// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// Package boottest_test boots this commit's guest through the vz driver. Run it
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

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vz"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	bootLimit   = time.Minute
	refusalWait = 20 * time.Second

	refusalLimit, powerOffLimit = 15 * time.Second, 5 * time.Second

	memory      = 2 << 30
	scratchSize = 2 << 30
)

// machine describes a VM with a fresh scratch disk over the published files in
// inputs, with an initrd that has the certificates of this boot. Without a workspace
// disk in work, the VM gets a new one. The image's disk stays in inputs, for all tests.
func machine(
	t *testing.T, work string, command ...string,
) (workload.Machine, supervisor.Config) {
	t.Helper()

	dir, inputs := t.TempDir(), inputs(t)
	base := filepath.Join(inputs, "base")
	scratch, signed := filepath.Join(dir, "scratch"), filepath.Join(dir, "initrd.signed")

	var cloneErr error

	if work == "" {
		work = filepath.Join(dir, "workspace")
		cloneErr = unix.Clonefile(filepath.Join(inputs, "workspace.ext4"), work, 0)
	}

	host, credentials, err := guestconn.New()
	cache, cacheErr := imagedisk.Open(filepath.Join(inputs, "images"))
	image, imageErr := cache.Image(t.Context(), filepath.Join(inputs, "oci"), "arm64", "")
	image.WorkingDir = "/workspace" // This is a mount.
	err = errors.Join(err, cloneErr, cacheErr, imageErr, os.WriteFile(scratch, nil, 0o600),
		os.Truncate(scratch, scratchSize),
		credentials.WriteInitrd(filepath.Join(inputs, "initrd"), signed))
	if err != nil {
		t.Fatal(err)
	}

	args := "panic=1"
	disks := []workload.Disk{
		{Name: "base", Path: base, ReadOnly: true},
		{Name: "scratch", Path: scratch, ReadOnly: false},
		{Name: "work", Path: work, ReadOnly: false},
		{Name: "image", Path: image.Disk, ReadOnly: true},
	}

	for _, disk := range disks[:3] {
		info, err := os.Stat(disk.Path)
		if err != nil || info == nil {
			// A panic, because nilaway doesn't know that t.Fatal ends the test.
			panic(fmt.Sprint("measure a disk: ", err))
		}

		args += fmt.Sprintf(" afakt.%s=%d", disk.Name, info.Size())
	}

	//nolint:exhaustruct_v5 // connect sets the rest.
	config := supervisor.Config{
		Host: host, Create: image.Container(command),
		SignedIn: func() {
			err := guestconn.DiscardInitrd(signed)
			if err != nil {
				t.Error(err)
			}
		},
	}

	return workload.Machine{
		Kernel: filepath.Join(inputs, "kernel"), Initrd: signed,
		CommandLine: args, VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort, Disks: disks,
	}, config
}

func inputs(t *testing.T) string {
	t.Helper()

	folder := os.Getenv("AFAKT_VZ_TEST")
	if folder == "" {
		t.Fatal("run images/vm-base/driver-test.sh, which sets AFAKT_VZ_TEST")
	}

	return folder
}

// boot starts a VM, and destroys it after the test.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func boot(t *testing.T, spec workload.Machine) port.VM {
	t.Helper()

	var driver vz.Driver

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() { destroy(t, running) })

	return running
}

// start boots a VM, signs its guest in, and has it make the container.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func start(t *testing.T, work string, command ...string) (port.VM, guest, workload.Machine) {
	t.Helper()

	spec, config := machine(t, work, command...)
	began := time.Now()
	running := boot(t, spec)

	connected, err := connect(t, running.Guest(), config)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("start to the guest's container: %v", time.Since(began))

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

// stop saves the workspace, after which the VM ends by itself.
func stop(t *testing.T, running port.VM, connected guest) {
	t.Helper()

	began := time.Now()

	err := connected.Save(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	t.Logf("save to the VM's end: %v", time.Since(began))
}

// The second boot has the first one's workspace. Its main process prints a file
// of that.
//
//nolint:paralleltest // It logs times, so it runs alone.
func TestBootAndShutdown(t *testing.T) {
	running, connected, spec := start(t, "")

	connected.expect(`"abc" "err\n" 7 <nil>`, "abc", "exec",
		command("sh", "-c", "cat; echo err >&2; exit 7"))
	connected.expect(`"/workspace\n1000\n" "" 0 <nil>`, "", "exec",
		command("sh", "-c", "pwd; id -u; echo kept >kept"))

	terminal, sleep := command("stty", "size"), command("sleep", "60")
	terminal.Tty, terminal.TtySize = new(true), &guestv1.TtySize{Width: 80, Height: 24}

	connected.expect(`"24 80\r\n" "" 0 <nil>`, "", "exec", terminal)

	// The terminal echoes the line, which arrives after the new size.
	resized := command("sh", "-c", "read -r _; stty size")
	resized.Tty, resized.TtySize = terminal.Tty, terminal.TtySize
	stream := connected.begin("exec", resized)

	err := stream.Resize(guestv1.TtySize{Width: 120, Height: 40})
	if err != nil {
		t.Error(err)
	}

	connected.expectEnd(`"\r\n40 120\r\n" "" 0 <nil>`, "\n", stream)
	time.AfterFunc(time.Second, func() {
		//nolint:exhaustruct_v5 // the command alone
		_, _ = connected.call("signal", guestv1.SignalParams{TaskId: &sleep.Id, Signal: "TERM"})
	})
	connected.expect(`"" "" 143 <nil>`, "", "exec", sleep)
	stop(t, running, connected)

	running, connected, _ = start(t, spec.Disks[2].Path, "sh", "-c", "pwd; cat kept")
	connected.expectMain(`"/workspace\nkept\n" "" 0 <nil>`)
	stop(t, running, connected)
}

// The second boot has the first one's workspace, and is held open.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestAttach(t *testing.T) {
	running, connected, spec := start(t, "", "sh", "-c",
		"touch started; head -c 3000000 /dev/zero | tr '\\0' x; exit 5")

	time.Sleep(time.Second)

	_, err := connected.call("exec", command("true"))
	if err == nil || !strings.Contains(err.Error(), "container_not_running") {
		t.Errorf("a command before the main process: %v", err)
	}

	connected.expectMain(fmt.Sprintf(`%q "" 5 <nil>`, strings.Repeat("x", 3_000_000)))

	if code := <-connected.exits; code != 5 {
		t.Errorf("the main process ended with %d", code)
	}

	stop(t, running, connected)

	running, connected, _ = start(t, spec.Disks[2].Path)
	connected.expect(`"started\n" "" 0 <nil>`, "", "exec", command("ls", "started"))
	stop(t, running, connected)
}

// The guest has the certificates of another boot.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestWrongCertificate(t *testing.T) {
	spec, _ := machine(t, "")
	_, other := machine(t, "")
	running, began := boot(t, spec), time.Now()

	_, err := connect(t, running.Guest(), other)
	if err == nil || !strings.Contains(err.Error(), "refused each other's certificates") ||
		time.Since(began) > refusalLimit {
		t.Errorf("got %v after %v", err, time.Since(began))
	}
}

// The guest powers itself off once its session is over.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestClosedSession(t *testing.T) {
	running, connected, _ := start(t, "")
	began := time.Now()

	connected.Close()
	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})

	if took := time.Since(began); took > powerOffLimit {
		t.Errorf("it took %v", took)
	}
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestDestroy(t *testing.T) {
	running, _, _ := start(t, "")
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
	spec, _ := machine(t, "")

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

	running := boot(t, spec)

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
		if err != nil ||
			!strings.Contains(string(name), "com.apple.Virtualization.VirtualMachine") {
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
	running, _, spec := start(t, "")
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
