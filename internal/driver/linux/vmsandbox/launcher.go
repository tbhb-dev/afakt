// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	// MinimumLandlockABI is the oldest Landlock version the launcher accepts.
	MinimumLandlockABI = 7

	// Modes of afakt-workload. The second runs only inside bubblewrap.
	confineMode = "confine-hypervisor"

	// Paths inside the sandbox.
	sandboxLauncher = "/launcher"
	sandboxBinary   = "/cloud-hypervisor"
	sandboxImages   = "/images"
	sandboxDisks    = "/disks"
	sandboxSockets  = "/sockets"
	kvmDevice       = "/dev/kvm"

	// The host's bubblewrap. It's never found through PATH, and it's the one path
	// that Ubuntu's AppArmor profile covers.
	bubblewrap = "/usr/bin/bwrap"

	roBind = "--ro-bind"
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

var (
	errSandboxPath   = errors.New("sandbox source must be an absolute, non-root path")
	errSandboxSource = errors.New("sandbox source has the wrong file type")
	errUntrusted     = errors.New("not a regular file that only root can write")
)

// HypervisorPaths identifies trusted, provisioned host paths for one hypervisor process.
// The image directory must contain only immutable images. The disk and socket
// directories belong to a single workload.
type HypervisorPaths struct {
	// launcher is the running, statically linked afakt-workload executable.
	launcher string
	// Binary is the statically linked hypervisor executable.
	Binary  string
	Images  string
	Disks   string
	Sockets string
}

// LaunchHypervisor replaces this process with bubblewrap, which runs the
// launcher's confinement mode. That mode applies Landlock and seccomp and then
// executes the hypervisor with args. It returns only when nothing started.
func LaunchHypervisor(ctx context.Context, paths HypervisorPaths, args []string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("bubblewrap: find the launcher: %w", err)
	}

	paths.launcher = self

	err = CheckHost(ctx)
	if err != nil {
		return err
	}

	setup, err := paths.BubblewrapArgs()
	if err != nil {
		return err
	}

	err = paths.checkSources(kvmDevice)
	if err != nil {
		return err
	}

	argv := append([]string{bubblewrap}, setup...)
	argv = append(argv, "--", sandboxLauncher, confineMode)
	argv = append(argv, args...)

	err = unix.Exec(bubblewrap, argv, []string{})

	return fmt.Errorf("bubblewrap: execute: %w", err)
}

// CheckHost checks that bubblewrap is trustworthy and can create a user
// namespace, and that the kernel's Landlock is new enough. The error says what
// to do, and the check changes nothing. A successful check does not imply that
// the confinement layers are applied.
func CheckHost(ctx context.Context) error {
	err := checkBubblewrap(bubblewrap)
	if err != nil {
		return err
	}

	err = checkUserNamespace(ctx, bubblewrap)
	if err != nil {
		return err
	}

	return checkLandlock()
}

// checkUserNamespace has the bubblewrap at path try to create one, because no
// single kernel setting says whether it can.
func checkUserNamespace(ctx context.Context, path string) error {
	const allow = "allow unprivileged user namespaces: set the user.max_user_namespaces " +
		"sysctl above 0, and kernel.unprivileged_userns_clone to 1 if it exists; on " +
		"Ubuntu, load an AppArmor profile that lets /usr/bin/bwrap create them"

	probe := exec.CommandContext(ctx, path,
		"--unshare-user", "--disable-userns", roBind, "/", "/", "--", "/bin/true")

	output, err := probe.CombinedOutput()
	if err != nil {
		return fmt.Errorf("bubblewrap: create a user namespace: %s: %w; %s",
			strings.TrimSpace(string(output)), err, allow)
	}

	return nil
}

// checkBubblewrap checks that only root can have written the program at path.
func checkBubblewrap(path string) error {
	const install = "install it with: sudo apt-get install --reinstall bubblewrap"

	var info unix.Stat_t

	err := unix.Stat(path, &info)
	if err == nil {
		err = checkRootProgram(info.Mode, info.Uid)
	}

	if err != nil {
		return fmt.Errorf("bubblewrap: %s: %w; %s", path, err, install)
	}

	return nil
}

func checkRootProgram(mode, owner uint32) error {
	const othersWrite = 0o022

	if mode&unix.S_IFMT != unix.S_IFREG || mode&othersWrite != 0 || owner != 0 {
		return fmt.Errorf("owner %d, mode %#o: %w", owner, mode&^unix.S_IFMT, errUntrusted)
	}

	return nil
}

// What to do about a kernel without a new enough Landlock.
const enableLandlock = "run Linux 6.15 or later with Landlock enabled; " +
	"check /sys/kernel/security/lsm for landlock in the active security modules"

func checkLandlock() error {
	abi, _, errno := unix.Syscall(
		unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION,
	)
	if errno != 0 {
		return fmt.Errorf("landlock: query the ABI: %w; %s", errno, enableLandlock)
	}

	return checkLandlockABI(abi)
}

func checkLandlockABI(abi uintptr) error {
	if abi < MinimumLandlockABI {
		return fmt.Errorf(
			"landlock: unsupported ABI %d: need at least %d: %w; %s",
			abi,
			MinimumLandlockABI,
			unix.ENOTSUP,
			enableLandlock,
		)
	}

	return nil
}

// BubblewrapArgs builds the namespace and mount setup for one workload. It
// selects no command.
func (p HypervisorPaths) BubblewrapArgs() ([]string, error) {
	for _, path := range []string{p.launcher, p.Binary, p.Images, p.Disks, p.Sockets} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
			return nil, fmt.Errorf("bubblewrap: %q: %w", path, errSandboxPath)
		}
	}

	// Bubblewrap always creates a new mount namespace.
	return []string{
		"--unshare-user", "--unshare-net", "--unshare-pid",
		"--unshare-ipc", "--unshare-uts", "--unshare-cgroup",
		"--disable-userns", "--cap-drop", "ALL", "--die-with-parent", "--new-session",
		"--clearenv", "--chdir", "/",
		roBind, p.launcher, sandboxLauncher,
		roBind, p.Binary, sandboxBinary,
		roBind, p.Images, sandboxImages,
		"--bind", p.Disks, sandboxDisks,
		"--bind", p.Sockets, sandboxSockets,
		"--proc", "/proc", "--dev", "/dev",
		"--dev-bind", kvmDevice, kvmDevice,
		"--remount-ro", "/dev", "--remount-ro", "/",
	}, nil
}

func (p HypervisorPaths) checkSources(kvm string) error {
	const executable = 0o111

	sources := []struct {
		path string
		ok   func(fs.FileMode) bool
	}{
		{p.launcher, func(m fs.FileMode) bool { return m.IsRegular() && m&executable != 0 }},
		{p.Binary, func(m fs.FileMode) bool { return m.IsRegular() && m&executable != 0 }},
		{p.Images, fs.FileMode.IsDir},
		{p.Disks, fs.FileMode.IsDir},
		{p.Sockets, fs.FileMode.IsDir},
		{kvm, func(m fs.FileMode) bool { return m&fs.ModeCharDevice != 0 }},
	}

	for _, source := range sources {
		info, err := os.Stat(source.path)
		if err != nil {
			return fmt.Errorf("bubblewrap: %w", err)
		}

		if !source.ok(info.Mode()) {
			return fmt.Errorf("bubblewrap: %q: %w", source.path, errSandboxSource)
		}
	}

	return nil
}
