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
	"runtime"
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

// The driver looks for the children of the launcher's first thread, because
// bubblewrap has no other. So the fake launcher stays on it, which only init can
// ask for.
func init() {
	if len(os.Args) > 1 && os.Args[1] == "launch-hypervisor" {
		runtime.LockOSThread()
	}
}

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
// It can first fill the console with control bytes. Its child can stand for
// bubblewrap's, which outlives the console pipe, or for a process that holds the
// console, in the launcher's group or out of it.
func fakeLauncher(args []string) int {
	run, mode := args[3], args[slices.Index(args, "--cmdline")+1]

	fmt.Println("console says", mode)

	if strings.Contains(mode, "flood") {
		fmt.Print(strings.Repeat("\x1b[2J\n", 300_000))
	}

	pid := os.Getpid()

	if strings.Contains(mode, "quiet") || strings.HasSuffix(mode, "stray") ||
		strings.HasSuffix(mode, "group") {
		//nolint:gosec,noctx // This test binary, which ends by itself.
		child := exec.Command(os.Args[0], "hold")
		child.SysProcAttr = new(syscall.SysProcAttr)
		child.SysProcAttr.Setsid = !strings.HasSuffix(mode, "group")

		if !strings.Contains(mode, "quiet") {
			child.Stdout = os.Stdout
		}

		if child.Start() != nil {
			return 70
		}

		pid = child.Process.Pid
		fmt.Println("child", pid)
	}

	switch {
	case strings.HasSuffix(mode, "fail"):
		return 3
	case strings.HasSuffix(mode, "hang"):
		time.Sleep(time.Hour)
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

// testDir has a short path, because Unix socket paths are limited, and a space.
func testDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "c h") //nolint:usetesting // t.TempDir is too long.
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

// alive reports whether the process exists and hasn't ended: a zombie, or one
// that is being reaped, has.
func alive(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	_, state, _ := strings.Cut(string(data), ") ")

	return err == nil && !strings.HasPrefix(state, "Z") && !strings.HasPrefix(state, "X")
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

	for mode, early := range map[string]error{
		"quiet": nil, "group": nil, "stray": context.DeadlineExceeded,
	} {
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

// A guest that shut down has stopped, though Destroy comes before the end.
func TestDestroyAfterShutdown(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	running, conn, _ := start(t, dir, "stray")

	// The connection closes once the launcher exits. Its child holds the console.
	_, writeErr := io.WriteString(conn, "0\n")
	_, readErr := io.ReadAll(conn)

	err := errors.Join(writeErr, readErr, running.Destroy(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	checkEnd(t, running, dir, workload.VMExit{Status: 0, Reason: workload.VMStopped})
}

// The guest's socket has the longest path, and Linux takes 107 bytes.
func TestSocketPathLimit(t *testing.T) {
	t.Parallel()

	for length, want := range map[int]string{107: "", 108: "(108 bytes, limit 107)"} {
		base := testDir(t)
		dir := filepath.Join(base, strings.Repeat("d", length-len(base+"//run/v.sock_1024")))

		err := os.Mkdir(dir, 0o700)
		if err != nil {
			t.Fatal(err)
		}

		running, err := testDriver(dir).Start(t.Context(), testVM(base, "wait"))
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%d bytes: Start = %v; want %q", length, err, want)
		}

		if running != nil {
			_ = running.Destroy(t.Context())
		}
	}
}

// The console file has size bytes, if size isn't 0. A child that it names has
// ended, and a quiet launcher names one.
func checkConsole(t *testing.T, dir, mode string, size int) {
	t.Helper()

	//nolint:gosec // The test's own folder.
	data, err := os.ReadFile(filepath.Join(dir, "console"))
	if err != nil || size > 0 && len(data) != size {
		t.Errorf("%s: console has %d bytes, %v; want %d", mode, len(data), err, size)
	}

	_, child, found := strings.Cut(string(data), "child ")
	if pid, _ := strconv.Atoi(strings.TrimSpace(child)); found && alive(pid) {
		t.Errorf("%s: the launcher's child %d is alive", mode, pid)
	}

	if !found && strings.HasPrefix(mode, "quiet") {
		t.Errorf("%s: no child started", mode)
	}
}

// A failed start says why in a short, quoted error, and leaves nothing. The
// console file stops at 1 MiB.
func TestStartFailures(t *testing.T) {
	t.Parallel()

	for mode, limit := range map[string]time.Duration{
		"fail":       time.Minute,
		"flood fail": time.Minute,
		"hang":       500 * time.Millisecond,
		"flood hang": 2 * time.Second,
		"quiet hang": 2 * time.Second, // Destroy comes before the API socket.
	} {
		dir := testDir(t)
		ctx, cancel := context.WithTimeout(t.Context(), limit)

		running, err := testDriver(dir).Start(ctx, testVM(dir, mode))

		cancel()

		want, size := "console says", 0
		if strings.HasPrefix(mode, "flood") {
			want, size = `\x1b[2J`, 1<<20
		}

		// Quoting makes at most four bytes of one.
		if running != nil || err == nil || !strings.Contains(err.Error(), want) ||
			strings.ContainsRune(err.Error(), '\x1b') || len(err.Error()) > 5*2048 {
			t.Errorf("%s: Start = %v, %.200q; want %q", mode, running, fmt.Sprint(err), want)
		}

		checkConsole(t, dir, mode, size)
		checkRemoved(t, dir)
	}
}
