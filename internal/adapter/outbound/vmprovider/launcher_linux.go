// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const minimumLandlockABI = 8

var _ error = unix.Errno(0)

var errSandboxPath = errors.New("sandbox source must be an absolute, non-root path")

// HypervisorPaths identifies trusted, provisioned host paths for one hypervisor process.
// The image directory must contain only immutable images. The disk and socket
// directories belong to a single workload.
type HypervisorPaths struct {
	Binary  string
	Images  string
	Disks   string
	Sockets string
}

// CheckHypervisorLauncher checks the prerequisites for Linux confinement.
// A successful check does not imply that the confinement layers are applied.
func CheckHypervisorLauncher() error {
	_, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("bubblewrap: %w", err)
	}

	abi, _, errno := unix.Syscall(
		unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION,
	)
	if errno != 0 {
		return fmt.Errorf("query Landlock ABI: %w", errno)
	}

	return checkLandlockABI(abi)
}

func checkLandlockABI(abi uintptr) error {
	if abi < minimumLandlockABI {
		return fmt.Errorf(
			"unsupported Landlock ABI %d: need at least %d: %w",
			abi,
			minimumLandlockABI,
			unix.ENOTSUP,
		)
	}

	return nil
}

// BubblewrapArgs builds the namespace and mount setup for one workload.
// The caller must arrange for the launcher to apply the remaining confinement
// layers before executing the hypervisor. This method selects no command.
func (p HypervisorPaths) BubblewrapArgs() ([]string, error) {
	for _, path := range []string{p.Binary, p.Images, p.Disks, p.Sockets} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
			return nil, fmt.Errorf("bubblewrap: %q: %w", path, errSandboxPath)
		}
	}

	// Bubblewrap always creates a new mount namespace.
	return []string{
		"--unshare-user", "--unshare-net", "--unshare-pid",
		"--unshare-ipc", "--unshare-uts", "--unshare-cgroup",
		"--disable-userns", "--cap-drop", "ALL", "--die-with-parent",
		"--clearenv", "--chdir", "/",
		"--ro-bind", p.Binary, "/cloud-hypervisor",
		"--ro-bind", p.Images, "/images",
		"--bind", p.Disks, "/disks",
		"--bind", p.Sockets, "/sockets",
		"--proc", "/proc", "--dev", "/dev",
		"--dev-bind", "/dev/kvm", "/dev/kvm",
	}, nil
}
