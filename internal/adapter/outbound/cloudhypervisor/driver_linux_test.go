// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor //nolint:testpackage // A fake program needs no KVM, bubblewrap or new kernel.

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

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	starterDir = "AFAKT_TEST_STARTER" // Makes the test binary start a VM and wait.
	guestPort  = 1024
	waitLimit  = 10 * time.Second
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

// TestMain also plays the launcher: the outer mode stands for bubblewrap, and
// the inner one for Cloud Hypervisor below it.
func TestMain(m *testing.M) {
	switch {
	case len(os.Args) > 1 && os.Args[1] == "launch-hypervisor":
		os.Exit(fakeSandbox(os.Args[2:]))
	case len(os.Args) > 1 && os.Args[1] == "confine-hypervisor":
		os.Exit(fakeHypervisor(os.Args[2:]))
	case os.Getenv(starterDir) != "":
		os.Exit(starter(os.Getenv(starterDir)))
	}

	os.Exit(m.Run())
}

func fakeSandbox(args []string) int {
	runtime.LockOSThread()

	//nolint:gosec,noctx // This test binary, for as long as its parent.
	child := exec.Command(os.Args[0], append([]string{"confine-hypervisor"}, args...)...)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	child.SysProcAttr = new(syscall.SysProcAttr)
	child.SysProcAttr.Pdeathsig = syscall.SIGKILL

	err := child.Run()

	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}

	if err != nil {
		return 70
	}

	return 0
}

// fakeHypervisor does what its command line says: fail or hang before the API
// socket, or else dial the guest's port and obey one line from the host.
func fakeHypervisor(args []string) int {
	run := args[3]
	mode := args[slices.Index(args, "--cmdline")+1]

	fmt.Println("console says", mode)

	switch {
	case strings.HasSuffix(mode, "fail-early"):
		return 3
	case strings.HasSuffix(mode, "hang-early"):
		time.Sleep(time.Hour)
	}

	socket := filepath.Join(run, apiName)

	api, err := new(net.ListenConfig).Listen(context.Background(), "unix", socket)
	if err != nil {
		return 71
	}
	defer func() { _ = api.Close() }()

	//nolint:gosec // The test's own folder.
	err = os.WriteFile(filepath.Join(run, "pid"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	if err != nil {
		return 72
	}

	//nolint:gosec,noctx // The socket in the test's own folder.
	conn, err := net.Dial("unix", fmt.Sprintf("%s_%d", filepath.Join(run, vsockName), guestPort))
	if err != nil {
		return 73
	}

	_, _ = io.WriteString(conn, "hello\n")

	line, _ := bufio.NewReader(conn).ReadString('\n')

	status, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		time.Sleep(time.Hour)
	}

	return status
}

// starter is the program that dies in TestDeathOfStarterEndsVM.
func starter(dir string) int {
	driver := testDriver(dir)

	running, err := driver.Start(context.Background(), testMachine(dir, "wait"))
	if err != nil || running == nil {
		fmt.Println(err)

		return 1
	}

	_, pid, err := greeting(running, dir)
	if err != nil {
		fmt.Println(err)

		return 1
	}

	fmt.Println(pid)
	time.Sleep(time.Hour)

	return 0
}

func testDriver(dir string) *Driver {
	self := os.Args[0]
	if !filepath.IsAbs(self) {
		self, _ = filepath.Abs(self)
	}

	driver := New(self, self, dir)
	driver.host = host{kvm: os.DevNull, bwrap: self, landlock: func() error { return nil }}

	return driver
}

func testMachine(dir, mode string) workload.Machine {
	return workload.Machine{
		Kernel: filepath.Join(dir, "vmlinuz"), Initrd: filepath.Join(dir, "initrd.img"),
		CommandLine: mode, VCPUs: 2, MemoryBytes: 512 << 20, GuestPort: guestPort,
		Disks: []workload.Disk{
			{Name: "base", Path: filepath.Join(dir, "base.img"), ReadOnly: true},
			{Name: "work", Path: filepath.Join(dir, "work.img"), ReadOnly: false},
		},
	}
}

// testDir has a short path, because Unix socket paths are limited.
func testDir(t *testing.T) string {
	t.Helper()

	// t.TempDir is too long for a socket.
	dir, err := os.MkdirTemp("/tmp", "ch") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for _, name := range []string{"vmlinuz", "initrd.img", "base.img", "work.img"} {
		err = os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// greeting accepts the fake guest and returns its connection and process ID.
func greeting(running port.VM, dir string) (net.Conn, int, error) {
	conn, err := running.Guest().Accept()
	if err != nil {
		return nil, 0, fmt.Errorf("accept: %w", err)
	}

	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || line != "hello\n" {
		return nil, 0, fmt.Errorf("greeting %q: %w", line, err)
	}

	//nolint:gosec // This test's own folder.
	data, err := os.ReadFile(filepath.Join(dir, "run", "pid"))
	if err != nil {
		return nil, 0, fmt.Errorf("read the process ID: %w", err)
	}

	pid, err := strconv.Atoi(string(data))
	if err != nil {
		return nil, 0, fmt.Errorf("process ID: %w", err)
	}

	return conn, pid, nil
}

//nolint:ireturn // The driver returns the VM port.
func start(t *testing.T, dir string) (port.VM, net.Conn, int) {
	t.Helper()

	running, err := testDriver(dir).Start(t.Context(), testMachine(dir, "wait"))
	if err != nil || running == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() { _ = running.Destroy(context.Background()) })

	conn, pid, err := greeting(running, dir)
	if err != nil {
		t.Fatal(err)
	}

	return running, conn, pid
}

func exitOf(t *testing.T, running port.VM) workload.VMExit {
	t.Helper()

	select {
	case exit := <-running.Exited():
		return exit
	case <-time.After(waitLimit):
		t.Fatal("no exit")

		return workload.VMExit{Status: 0, Reason: ""}
	}
}

// running reports whether the process exists and isn't just waiting to be reaped.
func running(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}

	_, state, _ := strings.Cut(string(data), ") ")

	return !strings.HasPrefix(state, "Z")
}

// checkGone checks that no process, socket or link of the VM is left.
func checkGone(t *testing.T, dir string, pid int) {
	t.Helper()

	if running(pid) {
		t.Errorf("process %d still runs", pid)
	}

	for _, name := range []string{"ro", "disks", "run"} {
		_, err := os.Lstat(filepath.Join(dir, name))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is left: %v", name, err)
		}
	}

	//nolint:gosec // This test's own folder.
	data, err := os.ReadFile(filepath.Join(dir, "work.img"))
	if err != nil || string(data) != "work.img" {
		t.Errorf("the disk's source = %q, %v", data, err)
	}
}

func TestEndOfVM(t *testing.T) {
	t.Parallel()

	for send, want := range map[string]workload.VMExit{
		"0\n": {Status: 0, Reason: workload.VMStopped},
		"9\n": {Status: 9, Reason: workload.VMFailed},
	} {
		dir := testDir(t)
		running, conn, pid := start(t, dir)

		_, err := io.WriteString(conn, send)
		if err != nil {
			t.Fatal(err)
		}

		got := exitOf(t, running)
		if got != want {
			t.Errorf("exit = %+v; want %+v", got, want)
		}

		checkGone(t, dir, pid)

		_, err = running.Guest().Accept()
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("Accept after the end: %v", err)
		}

		// Destroying an ended VM is safe, and reports no second end.
		err = running.Destroy(t.Context())
		if err != nil || len(running.Exited()) != 0 {
			t.Errorf("Destroy = %v, %d more exits", err, len(running.Exited()))
		}
	}
}

func TestDestroy(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	running, _, pid := start(t, dir)

	err := running.Destroy(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	checkGone(t, dir, pid)

	want := workload.VMExit{Status: 128 + int(unix.SIGKILL), Reason: workload.VMDestroyed}
	if got := exitOf(t, running); got != want {
		t.Errorf("exit = %+v; want %+v", got, want)
	}

	// The folder is free for another VM.
	next, _, _ := start(t, dir)

	err = next.Destroy(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeathOfStarterEndsVM(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	child := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // This test binary.
	child.Env = []string{starterDir + "=" + dir}

	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = child.Start()
	if err != nil {
		t.Fatal(err)
	}

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("starter: %s", line)
	}

	err = child.Process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	_ = child.Wait()

	for deadline := time.Now().Add(waitLimit); running(pid); time.Sleep(startPoll) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d outlived its starter", pid)
		}
	}
}

func TestStartFailures(t *testing.T) {
	t.Parallel()

	short := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 200*time.Millisecond)
	}

	for mode, want := range map[string]error{
		"fail-early": errEarlyExit,
		"hang-early": context.DeadlineExceeded,
	} {
		dir := testDir(t)
		ctx, cancel := context.WithCancel(t.Context())

		if mode == "hang-early" {
			ctx, cancel = short()
		}

		running, err := testDriver(dir).Start(ctx, testMachine(dir, mode))

		cancel()

		said := err != nil && strings.Contains(err.Error(), "console says")
		if running != nil || !errors.Is(err, want) || !said {
			t.Errorf("%s: Start = %v, %v; want %v with the console's words",
				mode, running, err, want)
		}

		checkGone(t, dir, 0)
	}
}

func TestStartLeavesAnotherVMAlone(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	_, _, pid := start(t, dir)

	_, err := testDriver(dir).Start(t.Context(), testMachine(dir, "wait"))
	if !errors.Is(err, fs.ErrExist) {
		t.Errorf("second Start = %v; want %v", err, fs.ErrExist)
	}

	_, err = os.Lstat(filepath.Join(dir, "run", apiName))
	if err != nil || !running(pid) {
		t.Errorf("the first VM was touched: %v", err)
	}
}

func TestBadMachine(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*workload.Machine){
		"no CPUs":     func(m *workload.Machine) { m.VCPUs = 0 },
		"odd memory":  func(m *workload.Machine) { m.MemoryBytes++ },
		"no port":     func(m *workload.Machine) { m.GuestPort = 0 },
		"disk path":   func(m *workload.Machine) { m.Disks[0].Name = "../x" },
		"taken name":  func(m *workload.Machine) { m.Disks[0].Name = kernelName },
		"no file":     func(m *workload.Machine) { m.Kernel += ".missing" },
		"a directory": func(m *workload.Machine) { m.Initrd = filepath.Dir(m.Initrd) },
	} {
		dir := testDir(t)
		machine := testMachine(dir, "wait")
		change(&machine)

		running, err := testDriver(dir).Start(t.Context(), machine)
		if running != nil || err == nil {
			t.Errorf("%s: Start = %v, %v", name, running, err)
		}

		checkGone(t, dir, 0)
	}
}

func TestMissingFromHost(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	absent := filepath.Join(dir, "absent")
	sealed := filepath.Join(dir, "sealed")

	err := os.WriteFile(sealed, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		change func(*Driver)
		words  string
	}{
		"no program": {func(d *Driver) { d.program = absent }, "install the static build"},
		"not executable": {
			func(d *Driver) { d.program = filepath.Join(dir, "vmlinuz") },
			"install the static build",
		},
		"no launcher": {func(d *Driver) { d.launcher = absent }, "install afakt-workload"},
		"no bwrap":    {func(d *Driver) { d.host.bwrap = absent }, "bubblewrap package"},
		"no KVM":      {func(d *Driver) { d.host.kvm = absent }, "load the kvm module"},
		"old kernel": {func(d *Driver) {
			d.host.landlock = func() error { return unix.ENOTSUP }
		}, "Linux 7.0 or later"},
	}
	// Root opens a file of any mode.
	if os.Geteuid() != 0 {
		cases["closed KVM"] = struct {
			change func(*Driver)
			words  string
		}{func(d *Driver) { d.host.kvm = sealed }, "add your user to the kvm group"}
	}

	for name, test := range cases {
		driver := testDriver(dir)
		test.change(driver)

		_, err = driver.Start(t.Context(), testMachine(dir, "wait"))
		if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), test.words) {
			t.Errorf("%s: Start = %v; want %q", name, err, test.words)
		}
	}
}

func TestHypervisorArgs(t *testing.T) {
	t.Parallel()

	got := strings.Join(hypervisorArgs(testMachine("/x", "panic=1")), " ")
	want := "--api-socket path=/sockets/api.sock --kernel /images/kernel " +
		"--initramfs /images/initrd --cmdline console=ttyS0 panic=1 --cpus boot=2 " +
		"--memory size=512M,thp=off --vsock cid=3,socket=/sockets/v.sock " +
		"--disk path=/images/base,readonly=on,image_type=raw,serial=afakt-base " +
		"path=/disks/work,image_type=raw,serial=afakt-work " +
		"--serial tty --console off --guest-reset-action exit-vmm --landlock --landlock-rules " +
		"path=/images,access=r path=/disks,access=rw path=/sockets,access=rw"

	if got != want {
		t.Errorf("arguments = %s\nwant %s", got, want)
	}
}

func TestConsoleLimit(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), consoleName)

	output, err := openConsole(path)
	if err != nil || output == nil {
		panic(fmt.Sprint("open the console: ", err))
	}

	for range 3 {
		count, writeErr := output.Write([]byte(strings.Repeat("x", consoleLimit/2)))
		if writeErr != nil || count != consoleLimit/2 {
			t.Fatal(count, writeErr)
		}
	}

	_, _ = output.Write([]byte("last words\n"))
	defer func() {
		closeErr := output.Close()
		if closeErr != nil {
			t.Error(closeErr)
		}
	}()

	checkSize(t, path, consoleLimit)

	if tail := output.tail(); len(tail) > tailLimit || !strings.HasSuffix(tail, "last words") {
		t.Errorf("tail of %d bytes: %q", len(tail), tail[max(0, len(tail)-20):])
	}
}

func checkSize(t *testing.T, path string, want int) {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // The test's own folder.
	if err != nil || len(data) != want {
		t.Errorf("console file: %d bytes, %v", len(data), err)
	}
}
