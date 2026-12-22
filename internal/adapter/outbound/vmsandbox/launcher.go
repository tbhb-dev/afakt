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
	MinimumLandlockABI = 8

	// Modes of afakt-workload. The second runs only inside bubblewrap.
	confineMode = "confine-hypervisor"

	// Paths inside the sandbox.
	sandboxLauncher = "/launcher"
	sandboxBinary   = "/cloud-hypervisor"
	sandboxImages   = "/images"
	sandboxDisks    = "/disks"
	sandboxSockets  = "/sockets"
	kvmDevice       = "/dev/kvm"

	roBind = "--ro-bind"
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

var (
	errSandboxPath   = errors.New("sandbox source must be an absolute, non-root path")
	errSandboxSource = errors.New("sandbox source has the wrong file type")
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

	err = checkHypervisorLauncher(ctx)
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

	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("bubblewrap: %w", err)
	}

	argv := append([]string{bwrap}, setup...)
	argv = append(argv, "--", sandboxLauncher, confineMode)
	argv = append(argv, args...)

	err = unix.Exec(bwrap, argv, []string{})

	return fmt.Errorf("bubblewrap: execute: %w", err)
}

// checkHypervisorLauncher checks that bubblewrap can create a user namespace
// and that the kernel's Landlock is new enough. A successful check does not
// imply that the confinement layers are applied.
func checkHypervisorLauncher(ctx context.Context) error {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("bubblewrap: %w", err)
	}

	//nolint:gosec // Every argument is fixed.
	probe := exec.CommandContext(ctx, bwrap,
		"--unshare-user", "--disable-userns", roBind, "/", "/", "--", "/bin/true")

	output, err := probe.CombinedOutput()
	if err != nil {
		return fmt.Errorf("bubblewrap: create a user namespace: %s: %w",
			strings.TrimSpace(string(output)), err)
	}

	return CheckLandlock()
}

// CheckLandlock reports whether the kernel's Landlock is new enough for the
// launcher.
func CheckLandlock() error {
	abi, _, errno := unix.Syscall(
		unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION,
	)
	if errno != 0 {
		return fmt.Errorf("landlock: query the ABI: %w", errno)
	}

	return checkLandlockABI(abi)
}

func checkLandlockABI(abi uintptr) error {
	if abi < MinimumLandlockABI {
		return fmt.Errorf(
			"landlock: unsupported ABI %d: need at least %d: %w",
			abi,
			MinimumLandlockABI,
			unix.ENOTSUP,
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
