// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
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

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor"
)

// The driver looks for the children of the launcher's first thread, because
// bubblewrap has no other. So the fake launcher stays on it, which only init can
// ask for.
func init() { //nolint:gochecknoinits // Only init runs on the first thread.
	if len(os.Args) > 1 && os.Args[1] == "launch-hypervisor" {
		runtime.LockOSThread()
	}
}

// TestMain also plays the launcher, with the hypervisor and guest inside it.
func TestMain(m *testing.M) {
	switch {
	case len(os.Args) > 1 && os.Args[1] == "launch-hypervisor":
		os.Exit(fakeLauncher(os.Args[2:]))
	case len(os.Args) > 2 && os.Args[1] == "starter":
		starter(os.Args[2])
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
// console, in the launcher's group or out of it. An orphan stays once its
// connection closes.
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

	return obey(conn, mode)
}

// obey returns the exit status that the host sends.
func obey(conn net.Conn, mode string) int {
	line, _ := bufio.NewReader(conn).ReadString('\n')
	status, _ := strconv.Atoi(strings.TrimSpace(line))

	if strings.HasSuffix(mode, "orphan") {
		time.Sleep(time.Hour)
	}

	return status
}

func testVM(dir, mode string) workloads.Machine {
	return workloads.Machine{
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
//nolint:ireturn // The test passes on the VM that Start returned.
func start(t *testing.T, dir, mode string) (hypervisor.VM, net.Conn, int) {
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

// testDriver runs this binary as hypervisor and launcher, on a host that lacks
// nothing: a fake needs no KVM, bubblewrap or new kernel.
func testDriver(dir string) *cloudhypervisor.Driver {
	self, _ := os.Executable()
	driver := cloudhypervisor.New(self, self, dir)
	driver.FakeHost(os.DevNull, func(context.Context) error { return nil })

	return driver
}

// alive reports whether the process exists and hasn't ended: a zombie, or one
// that is being reaped, has.
func alive(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	_, state, _ := strings.Cut(string(data), ") ")

	return err == nil && !strings.HasPrefix(state, "Z") && !strings.HasPrefix(state, "X")
}

// checkEnd checks the one exit, and that no folder of the VM is left.
func checkEnd(t *testing.T, running hypervisor.VM, dir string, want workloads.VMExit) {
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
	t.Setenv("TMPDIR", "/tmp") // Keep the guest socket path short.

	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for send, want := range map[string]workloads.VMExit{
		"0": {Status: 0, Reason: workloads.VMStopped},
		"9": {Status: 9, Reason: workloads.VMFailed},
	} {
		dir := t.TempDir()

		err := os.WriteFile(filepath.Join(dir, "boot.img"), nil, 0o600)
		if err != nil {
			t.Fatal(err)
		}

		running, conn, _ := start(t, dir, "wait")

		_, err = io.WriteString(conn, send+"\n")
		if err != nil {
			t.Fatal(err)
		}

		checkEnd(t, running, dir, want)
	}

	if !strings.Contains(
		logs.String(),
		`msg="the hypervisor failed" status=9 console="console says console=ttyS0 wait\n"`,
	) {
		t.Errorf("failure log: %q", &logs)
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
		checkEnd(t, running, dir, workloads.VMExit{Status: 128 + 9, Reason: workloads.VMDestroyed})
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

	checkEnd(t, running, dir, workloads.VMExit{Status: 0, Reason: workloads.VMStopped})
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

// starter starts a VM, prints the launcher's process ID and waits to be killed.
func starter(dir string) {
	running, err := testDriver(dir).Start(context.Background(), testVM(dir, "orphan"))
	if err != nil || running == nil {
		// A panic, because nilaway doesn't know that os.Exit ends the program.
		panic(fmt.Sprint("start: ", err))
	}

	conn, err := running.Guest().Accept()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	_, _ = io.Copy(os.Stdout, conn)

	time.Sleep(time.Hour)
}

func TestVMEndsWithItsStarter(t *testing.T) {
	t.Parallel()

	//nolint:gosec // This test binary.
	child := exec.CommandContext(t.Context(), os.Args[0], "starter", testDir(t))

	out, err := child.StdoutPipe()
	if err == nil {
		err = child.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	line, readErr := bufio.NewReader(out).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimSpace(line))

	err = errors.Join(readErr, err, child.Process.Kill())
	_ = child.Wait()

	if err != nil {
		t.Fatalf("starter said %q: %v", line, err)
	}

	for deadline := time.Now().Add(10 * time.Second); alive(pid); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)

			t.Fatalf("the launcher %d outlived its starter", pid)
		}
	}
}

// A host that lacks a part gives one error that names it, to CheckHost and to
// Start, and neither makes anything.
func TestMissingFromHost(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	absent := filepath.Join(dir, "absent")
	sealed := filepath.Join(dir, "sealed")
	self, _ := os.Executable()
	passes := func(context.Context) error { return nil }
	fails := func(context.Context) error { return errors.ErrUnsupported }

	err := os.WriteFile(sealed, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	type hostCase struct {
		program, launcher, kvm string
		sandbox                func(context.Context) error
		want                   string
	}

	cases := []hostCase{
		{
			absent,
			self,
			os.DevNull,
			passes,
			"cloud-hypervisor is missing beside afakt-workload: install the release again",
		},
		{sealed, self, os.DevNull, passes, "not an executable file"},
		{dir, self, os.DevNull, passes, "not an executable file"},
		{self, absent, os.DevNull, passes, "install afakt-workload"},
		{self, self, os.DevNull, fails, "the sandbox can't run: unsupported operation"},
		{self, self, absent, passes, "load the kvm module"},
	}
	// Root opens a file of any mode.
	if os.Geteuid() != 0 {
		cases = append(cases,
			hostCase{self, self, sealed, passes, "add your user to the kvm group"})
	}

	for _, test := range cases {
		driver := cloudhypervisor.New(test.program, test.launcher, dir)
		driver.FakeHost(test.kvm, test.sandbox)

		checkRefused(t, driver, dir, test.want)
	}
}

// checkRefused checks that CheckHost and Start both say want, and make nothing.
func checkRefused(t *testing.T, driver *cloudhypervisor.Driver, dir, want string) {
	t.Helper()

	checked := driver.CheckHost(t.Context())
	running, err := driver.Start(t.Context(), testVM(dir, "wait"))

	for call, got := range map[string]error{"CheckHost": checked, "Start": err} {
		if !errors.Is(got, cloudhypervisor.ErrUnavailable) || !strings.Contains(got.Error(), want) {
			t.Errorf("%s = %v; want %q", call, got, want)
		}
	}

	if running != nil {
		t.Errorf("%s: Start returned a VM", want)
	}

	checkRemoved(t, dir)

	_, err = os.Lstat(filepath.Join(dir, "console"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: console file: %v", want, err)
	}
}

// A check of a host that lacks nothing makes nothing either.
func TestCheckHostMakesNothing(t *testing.T) {
	t.Parallel()

	dir := testDir(t)

	err := testDriver(dir).CheckHost(t.Context())
	if err != nil {
		t.Errorf("CheckHost = %v; want nil", err)
	}

	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 { // The boot image that testDir made.
		t.Errorf("the folder has %v, %v", left, err)
	}
}

// A check that the caller stopped says nothing about the host.
func TestStoppedHostCheck(t *testing.T) {
	t.Parallel()

	dir := testDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	driver := testDriver(dir)
	driver.FakeHost(os.DevNull, func(context.Context) error {
		cancel()

		return errors.ErrUnsupported
	})

	_, err := driver.Start(ctx, testVM(dir, "wait"))
	if !errors.Is(err, context.Canceled) || errors.Is(err, cloudhypervisor.ErrUnavailable) {
		t.Errorf("Start = %v; want %v", err, context.Canceled)
	}
}
