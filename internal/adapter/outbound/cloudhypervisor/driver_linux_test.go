// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/cloudhypervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// TestMain also plays the launcher, with the hypervisor and guest inside it.
func TestMain(m *testing.M) {
	switch {
	case len(os.Args) > 1 && os.Args[1] == "launch-hypervisor":
		os.Exit(fakeLauncher(os.Args[2:]))
	case len(os.Args) > 1 && os.Args[1] == "hold":
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}

	os.Exit(m.Run())
}

// fakeLauncher does what the kernel command line says. It fails or hangs before
// the API socket, or connects as the guest and exits with the status it reads.
// Its child can stand for bubblewrap's, which outlives the console pipe, or for
// a process of the VM that holds the console and left the group.
func fakeLauncher(args []string) int {
	run, mode := args[3], args[slices.Index(args, "--cmdline")+1]

	fmt.Println("console says", mode)

	switch {
	case strings.HasSuffix(mode, "fail"):
		return 3
	case strings.HasSuffix(mode, "hang"):
		time.Sleep(time.Hour)
	}

	pid := os.Getpid()

	if strings.HasSuffix(mode, "quiet") || strings.HasSuffix(mode, "stray") {
		//nolint:gosec,noctx // This test binary, which ends by itself.
		child := exec.Command(os.Args[0], "hold")
		child.SysProcAttr = new(syscall.SysProcAttr)
		child.SysProcAttr.Setsid = true

		if strings.HasSuffix(mode, "stray") {
			child.Stdout = os.Stdout
		}

		if child.Start() != nil {
			return 70
		}

		pid = child.Process.Pid
	}

	_, listenErr := new(net.ListenConfig).Listen(context.Background(), "unix",
		filepath.Join(run, "api.sock"))

	//nolint:gosec,noctx // The socket in the test's own folder.
	conn, err := net.Dial("unix", filepath.Join(run, "v.sock_1024"))
	if errors.Join(listenErr, err) != nil {
		return 71
	}

	_, _ = fmt.Fprintln(conn, pid)

	line, _ := bufio.NewReader(conn).ReadString('\n')
	status, _ := strconv.Atoi(strings.TrimSpace(line))

	return status
}

func testVM(dir, mode string) workload.Machine {
	return workload.Machine{
		Kernel: filepath.Join(dir, "boot.img"), Initrd: filepath.Join(dir, "boot.img"),
		CommandLine: mode, VCPUs: 1, MemoryBytes: 1 << 29, GuestPort: 1024, Disks: nil,
	}
}

// testDir has a short path, because Unix socket paths are limited.
func testDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "ch") //nolint:usetesting // t.TempDir is too long.
	if err == nil {
		t.Cleanup(func() { _ = os.RemoveAll(dir) })

		err = os.WriteFile(filepath.Join(dir, "boot.img"), nil, 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}

	return dir
}

// start returns a VM, its guest's connection and the process that the guest names.
//
//nolint:ireturn // The driver returns the VM port.
func start(t *testing.T, dir, mode string) (port.VM, net.Conn, int) {
	t.Helper()

	running, err := testDriver(dir).Start(t.Context(), testVM(dir, mode))
	if err != nil || running == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() { _ = running.Destroy(context.Background()) })

	conn, err := running.Guest().Accept()
	if err != nil {
		t.Fatal(err)
	}

	line, readErr := bufio.NewReader(conn).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimSpace(line))

	if errors.Join(readErr, err) != nil {
		t.Fatal(readErr, err)
	}

	return running, conn, pid
}

func testDriver(dir string) *cloudhypervisor.Driver {
	self, _ := os.Executable()

	return cloudhypervisor.New(self, self, dir)
}

// alive reports whether the process exists and isn't just waiting to be reaped.
func alive(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	_, state, _ := strings.Cut(string(data), ") ")

	return err == nil && !strings.HasPrefix(state, "Z")
}

// checkEnd checks the one exit, and that no folder of the VM is left.
func checkEnd(t *testing.T, running port.VM, dir string, want workload.VMExit) {
	t.Helper()

	if exit := <-running.Exited(); exit != want {
		t.Errorf("exit = %+v; want %+v", exit, want)
	}

	checkRemoved(t, dir)
}

func checkRemoved(t *testing.T, dir string) {
	t.Helper()

	for _, name := range []string{"ro", "disks", "run"} {
		_, err := os.Lstat(filepath.Join(dir, name))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is left: %v", name, err)
		}
	}
}

func TestEndOfVM(t *testing.T) {
	t.Parallel()

	for send, want := range map[string]workload.VMExit{
		"0": {Status: 0, Reason: workload.VMStopped},
		"9": {Status: 9, Reason: workload.VMFailed},
	} {
		dir := testDir(t)
		running, conn, _ := start(t, dir, "wait")

		_, err := io.WriteString(conn, send+"\n")
		if err != nil {
			t.Fatal(err)
		}

		checkEnd(t, running, dir, want)
	}
}

// Destroy ends bubblewrap's child. While another process holds the console, the
// VM hasn't ended.
func TestDestroy(t *testing.T) {
	t.Parallel()

	for mode, early := range map[string]error{"quiet": nil, "stray": context.DeadlineExceeded} {
		dir := testDir(t)
		running, _, pid := start(t, dir, mode)

		short, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := running.Destroy(short)
		if !errors.Is(err, early) {
			t.Errorf("%s: first Destroy = %v; want %v", mode, err, early)
		}

		err = running.Destroy(t.Context())
		if err != nil || alive(pid) {
			t.Errorf("%s: Destroy = %v, process %d alive: %t", mode, err, pid, alive(pid))
		}

		// SIGKILL.
		checkEnd(t, running, dir, workload.VMExit{Status: 128 + 9, Reason: workload.VMDestroyed})
	}
}

// A failed start says why, and leaves nothing.
func TestStartFailures(t *testing.T) {
	t.Parallel()

	for mode, limit := range map[string]time.Duration{
		"fail": time.Minute,
		"hang": 500 * time.Millisecond,
	} {
		dir := testDir(t)
		ctx, cancel := context.WithTimeout(t.Context(), limit)

		running, err := testDriver(dir).Start(ctx, testVM(dir, mode))

		cancel()

		if running != nil || err == nil || !strings.Contains(err.Error(), "console says") {
			t.Errorf("%s: Start = %v, %v; want the console's words", mode, running, err)
		}

		checkRemoved(t, dir)
	}
}
