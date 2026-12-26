// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox //nolint:testpackage // Check the minimum kernel ABI without relying on the test kernel.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	testHypervisor = "/tools/cloud-hypervisor"
	testLauncher   = "/tools/afakt-workload"

	// confinedRoot makes the test binary probe the layers below this directory.
	confinedRoot = "AFAKT_TEST_CONFINED_ROOT"
)

var errProbe = errors.New("unexpected result")

func TestMain(m *testing.M) {
	root := os.Getenv(confinedRoot)
	if root == "" {
		os.Exit(m.Run())
	}

	err := probeConfinement(root)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}

	os.Exit(0)
}

// probeConfinement confines this thread for good and checks what it may still do.
func probeConfinement(root string) error {
	runtime.LockOSThread()

	inherited, err := unix.Open(os.DevNull, unix.O_RDONLY, 0)
	if err != nil {
		return fmt.Errorf("open a descriptor to inherit: %w", err)
	}

	err = confine(mountRules(root))
	if err != nil {
		return fmt.Errorf("confine: %w", err)
	}

	flags, err := unix.FcntlInt(uintptr(inherited), unix.F_GETFD, 0)
	if err != nil || flags&unix.FD_CLOEXEC == 0 {
		return fmt.Errorf("%w: inherited descriptor stays open: %d, %w", errProbe, flags, err)
	}

	var failures []error

	for _, probe := range slices.Concat(fileProbes(root), systemProbes(), namespaceProbes()) {
		got := probe.try()
		if !errors.Is(got, probe.want) {
			failure := fmt.Errorf("%w: %s: got %w, want %w", errProbe, probe.name, got, probe.want)
			failures = append(failures, failure)
		}
	}

	return errors.Join(failures...)
}

type confinementProbe struct {
	name string
	want error
	try  func() error
}

//nolint:wrapcheck // The probes compare the raw errors.
func fileProbes(root string) []confinementProbe {
	path := func(name string) string { return filepath.Join(root, name) }
	open := func(name string, flags int) func() error {
		return func() error {
			fd, err := unix.Open(path(name), flags, 0o600)
			if err == nil {
				err = unix.Close(fd)
			}

			return err
		}
	}

	return []confinementProbe{
		{"read image", nil, open("images/disk", unix.O_RDONLY)},
		{"write image", unix.EACCES, open("images/disk", unix.O_WRONLY)},
		{"write disk", nil, open("disks/disk", unix.O_RDWR)},
		{"create disk", unix.EACCES, open("disks/new", unix.O_CREAT|unix.O_WRONLY)},
		{"read outside", unix.EACCES, open("secret", unix.O_RDONLY)},
		{"create lock file", nil, open("sockets/api.sock.lock", unix.O_CREAT|unix.O_WRONLY)},
		{"create socket", nil, func() error {
			var config net.ListenConfig

			listener, err := config.Listen(context.Background(), "unix", path("sockets/api.sock"))
			if err == nil {
				err = listener.Close()
			}

			return err
		}},
		{"create directory", unix.EACCES, func() error {
			return unix.Mkdir(path("sockets/dir"), 0o700)
		}},
		{"symlink", unix.EPERM, func() error { return os.Symlink("x", path("sockets/link")) }},
		{"hard link", unix.EPERM, func() error {
			return os.Link(path("sockets/api.sock.lock"), path("sockets/hard"))
		}},
		{"start a shell", unix.EACCES, func() error {
			return unix.Exec("/bin/sh", []string{"sh"}, nil)
		}},
	}
}

//nolint:wrapcheck // The probes compare the raw errors.
func systemProbes() []confinementProbe {
	socket := func(family int) func() error {
		return func() error {
			fd, err := unix.Socket(family, unix.SOCK_STREAM, 0)
			if err == nil {
				err = unix.Close(fd)
			}

			return err
		}
	}
	parent := os.Getppid()

	return []confinementProbe{
		{"Unix socket", nil, socket(unix.AF_UNIX)},
		{"IPv4 socket", unix.EPERM, socket(unix.AF_INET)},
		{"io_uring", unix.EPERM, func() error {
			_, _, errno := unix.Syscall(unix.SYS_IO_URING_SETUP, 1, 0, 0)

			return errno
		}},
		{"trace", unix.EPERM, func() error { return unix.PtraceAttach(parent) }},
		{"signal itself", nil, func() error { return unix.Kill(os.Getpid(), 0) }},
		{"signal another process", unix.EPERM, func() error { return unix.Kill(parent, 0) }},
		{"signal another thread group", unix.EPERM, func() error {
			_, _, errno := unix.Syscall(unix.SYS_TKILL, uintptr(parent), 0, 0)

			return errno
		}},
	}
}

// namespaceProbes try each way to a new namespace without ever making one. The
// kernel alone allows unshare of nothing, answers clone3 without arguments with
// EINVAL, and refuses a thread without shared signal handlers with EINVAL,
// whatever other flags come with it.
//
//nolint:wrapcheck // The probes compare the raw errors.
func namespaceProbes() []confinementProbe {
	clone := func(flags uintptr) func() error {
		return func() error {
			_, _, errno := unix.RawSyscall6(unix.SYS_CLONE, flags|unix.CLONE_THREAD, 0, 0, 0, 0, 0)

			return errno
		}
	}

	return []confinementProbe{
		{"unshare", unix.EPERM, func() error { return unix.Unshare(0) }},
		{"clone3", unix.ENOSYS, func() error {
			_, _, errno := unix.Syscall(unix.SYS_CLONE3, 0, 0, 0)

			return errno
		}},
		{"clone without a namespace", unix.EINVAL, clone(0)},
		{"new mount namespace", unix.EPERM, clone(unix.CLONE_NEWNS)},
		{"new cgroup namespace", unix.EPERM, clone(unix.CLONE_NEWCGROUP)},
		{"new UTS namespace", unix.EPERM, clone(unix.CLONE_NEWUTS)},
		{"new IPC namespace", unix.EPERM, clone(unix.CLONE_NEWIPC)},
		{"new user namespace", unix.EPERM, clone(unix.CLONE_NEWUSER)},
		{"new PID namespace", unix.EPERM, clone(unix.CLONE_NEWPID)},
		{"new network namespace", unix.EPERM, clone(unix.CLONE_NEWNET)},
	}
}

func TestConfinement(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for _, dir := range []string{"images", "disks", "sockets"} {
		err := os.Mkdir(filepath.Join(root, dir), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, file := range []string{"cloud-hypervisor", "images/disk", "disks/disk", "secret"} {
		err := os.WriteFile(filepath.Join(root, file), nil, 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	child := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // This test binary.
	child.Env = []string{confinedRoot + "=" + root}

	output, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("confined probes: %v\n%s", err, output)
	}
}

func TestFailedLayerIsNamed(t *testing.T) {
	t.Parallel()

	// A missing path stops Landlock before it restricts the test process.
	err := applyLandlock(mountRules(t.TempDir()))
	if err == nil || !errors.Is(err, unix.ENOENT) || !strings.HasPrefix(err.Error(), "landlock: ") {
		t.Errorf("Landlock failure = %v", err)
	}

	_, err = seccompFilter("riscv64", 1)
	if err == nil || !errors.Is(err, unix.ENOTSUP) || !strings.HasPrefix(err.Error(), "seccomp: ") {
		t.Errorf("seccomp failure = %v", err)
	}
}

func TestLauncherRejectsBadSources(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	program := filepath.Join(dir, "program")

	err := os.WriteFile(program, nil, 0o700) //nolint:gosec // The launcher requires an executable.
	if err != nil {
		t.Fatal(err)
	}

	good := HypervisorPaths{
		launcher: program,
		Binary:   program,
		Images:   dir,
		Disks:    dir,
		Sockets:  dir,
	}

	err = good.checkSources(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	missing := good
	missing.Binary = filepath.Join(dir, "missing")

	wrongType := good
	wrongType.Disks = program

	for name, check := range map[string]error{
		"missing binary": missing.checkSources(os.DevNull),
		"disk file":      wrongType.checkSources(os.DevNull),
		"no KVM device":  good.checkSources(program),
	} {
		if check == nil || !strings.HasPrefix(check.Error(), "bubblewrap: ") {
			t.Errorf("%s: error = %v", name, check)
		}
	}
}

func TestBubblewrapArgs(t *testing.T) {
	t.Parallel()

	paths := HypervisorPaths{
		launcher: testLauncher,
		Binary:   testHypervisor,
		Images:   "/workload/images",
		Disks:    "/workload/disks",
		Sockets:  "/workload/sockets",
	}

	args, err := paths.BubblewrapArgs()
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"--unshare-user", "--unshare-net", "--unshare-pid",
		"--unshare-ipc", "--unshare-uts", "--unshare-cgroup",
		"--disable-userns", "--cap-drop", "ALL", "--die-with-parent", "--new-session",
		"--clearenv", "--chdir", "/",
		roBind, testLauncher, "/launcher",
		roBind, testHypervisor, "/cloud-hypervisor",
		roBind, "/workload/images", "/images",
		"--bind", "/workload/disks", "/disks", "--bind", "/workload/sockets", "/sockets",
		"--proc", "/proc", "--dev", "/dev", "--dev-bind", "/dev/kvm", "/dev/kvm",
		"--remount-ro", "/dev", "--remount-ro", "/",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("bubblewrap arguments = %q; want %q", args, want)
	}
}

func TestBubblewrapRejectsInvalidSources(t *testing.T) {
	t.Parallel()

	for _, source := range []string{"", "/", "images", "/workload/../images"} {
		paths := HypervisorPaths{
			launcher: testLauncher,
			Binary:   testHypervisor,
			Images:   source,
			Disks:    "/disks",
			Sockets:  "/sockets",
		}

		args, err := paths.BubblewrapArgs()
		if !errors.Is(err, errSandboxPath) || args != nil {
			t.Errorf("source %q: arguments = %q, error = %v", source, args, err)
		}
	}
}

func TestMinimumLandlockABI(t *testing.T) {
	t.Parallel()

	for abi := range uintptr(7) {
		err := checkLandlockABI(abi)
		if err == nil || !errors.Is(err, unix.ENOTSUP) ||
			!strings.Contains(err.Error(), "Linux 6.15") ||
			!strings.Contains(err.Error(), "/sys/kernel/security/lsm") {
			t.Errorf("ABI %d: expected Landlock unsupported error, got %v", abi, err)
		}
	}

	for abi := uintptr(7); abi <= 9; abi++ {
		err := checkLandlockABI(abi)
		if err != nil {
			t.Errorf("ABI %d: %v", abi, err)
		}
	}
}

func TestUntrustedBubblewrap(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	err := checkBubblewrap(filepath.Join(dir, "bwrap"))
	if err == nil || !errors.Is(err, unix.ENOENT) ||
		!strings.Contains(err.Error(), "apt-get install") {
		t.Errorf("missing bubblewrap: error = %v", err)
	}

	err = checkBubblewrap(dir)
	if err == nil || !errors.Is(err, errUntrusted) ||
		!strings.Contains(err.Error(), "apt-get install") {
		t.Errorf("a directory for bubblewrap: error = %v", err)
	}

	for name, file := range map[string]struct {
		mode, owner uint32
		want        error
	}{
		"as installed":      {unix.S_IFREG | 0o755, 0, nil},
		"setuid":            {unix.S_IFREG | unix.S_ISUID | 0o755, 0, nil},
		"another owner":     {unix.S_IFREG | 0o755, 1000, errUntrusted},
		"writable by group": {unix.S_IFREG | 0o775, 0, errUntrusted},
		"writable by all":   {unix.S_IFREG | 0o757, 0, errUntrusted},
	} {
		got := checkRootProgram(file.mode, file.owner)
		if !errors.Is(got, file.want) {
			t.Errorf("%s: error = %v, want %v", name, got, file.want)
		}
	}
}

// A bubblewrap that can't make a user namespace gets an error that says how to
// allow them.
func TestUserNamespaceRefused(t *testing.T) {
	t.Parallel()

	err := checkUserNamespace(t.Context(), "/bin/false")
	if err == nil || !strings.Contains(err.Error(), "allow unprivileged user namespaces") {
		t.Errorf("checkUserNamespace = %v", err)
	}
}
