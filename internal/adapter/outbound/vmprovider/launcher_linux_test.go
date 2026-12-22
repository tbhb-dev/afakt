// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Check the minimum kernel ABI without relying on the test kernel.

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const testHypervisor = "/tools/cloud-hypervisor"

func TestBubblewrapArgs(t *testing.T) {
	t.Parallel()

	paths := HypervisorPaths{
		Binary:  testHypervisor,
		Images:  "/workload/images",
		Disks:   "/workload/disks",
		Sockets: "/workload/sockets",
	}

	args, err := paths.BubblewrapArgs()
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"--unshare-user", "--unshare-net", "--unshare-pid",
		"--unshare-ipc", "--unshare-uts", "--unshare-cgroup",
		"--disable-userns", "--cap-drop", "ALL", "--die-with-parent", "--clearenv", "--chdir", "/",
		"--ro-bind", testHypervisor, "/cloud-hypervisor",
		"--ro-bind", "/workload/images", "/images",
		"--bind", "/workload/disks", "/disks", "--bind", "/workload/sockets", "/sockets",
		"--proc", "/proc", "--dev", "/dev", "--dev-bind", "/dev/kvm", "/dev/kvm",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("bubblewrap arguments = %q; want %q", args, want)
	}
}

func TestBubblewrapRejectsInvalidSources(t *testing.T) {
	t.Parallel()

	for _, source := range []string{"", "/", "images", "/workload/../images"} {
		paths := HypervisorPaths{
			Binary:  testHypervisor,
			Images:  source,
			Disks:   "/disks",
			Sockets: "/sockets",
		}

		args, err := paths.BubblewrapArgs()
		if !errors.Is(err, errSandboxPath) || args != nil {
			t.Errorf("source %q: arguments = %q, error = %v", source, args, err)
		}
	}
}

func TestMinimumLandlockABI(t *testing.T) {
	t.Parallel()

	for _, abi := range []uintptr{0, 7} {
		err := checkLandlockABI(abi)
		if err == nil || !errors.Is(err, unix.ENOTSUP) ||
			!strings.Contains(err.Error(), "Landlock") {
			t.Errorf("ABI %d: expected Landlock unsupported error, got %v", abi, err)
		}
	}

	for _, abi := range []uintptr{8, 9} {
		err := checkLandlockABI(abi)
		if err != nil {
			t.Errorf("ABI %d: %v", abi, err)
		}
	}
}

func TestLauncherMissingBubblewrap(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	err := CheckHypervisorLauncher()
	if err == nil || !strings.Contains(err.Error(), "bubblewrap") {
		t.Fatalf("expected bubblewrap prerequisite error, got %v", err)
	}
}
