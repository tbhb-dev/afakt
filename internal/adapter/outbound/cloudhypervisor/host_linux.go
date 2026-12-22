// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// ErrUnavailable reports what a host lacks to run a VM.
var ErrUnavailable = errors.New("cloud-hypervisor is unavailable")

var errNotProgram = errors.New("not an executable file")

// host is what a VM needs from this system.
type host struct {
	kvm, bwrap string
	landlock   func() error
}

// check names the first thing that is missing, and how to fix it.
func (h host) check(program, launcher string) error {
	missing := func(what string, err error) error {
		return fmt.Errorf("%w: %s: %w", ErrUnavailable, what, err)
	}

	err := h.landlock()
	if err != nil {
		return missing("needs Linux 7.0 or later with Landlock enabled: upgrade the kernel, "+
			"or add landlock to the lsm= boot option", err)
	}

	err = checkProgram(program)
	if err != nil {
		return missing("install the static build of Cloud Hypervisor (cloud-hypervisor-static) "+
			"and point afakt at it", err)
	}

	err = checkProgram(launcher)
	if err != nil {
		return missing("install afakt-workload", err)
	}

	err = checkProgram(h.bwrap)
	if err != nil {
		return missing("install your distribution's bubblewrap package", err)
	}

	device, err := unix.Open(h.kvm, unix.O_RDWR|unix.O_CLOEXEC, 0)

	switch {
	case errors.Is(err, fs.ErrPermission):
		return missing("no access to "+h.kvm+": add your user to the kvm group, then log in "+
			"again (a user service also needs the user manager restarted)", err)
	case err != nil:
		return missing("can't open "+h.kvm+": turn on virtualization in the firmware, or "+
			"nested virtualization for a VM, and load the kvm module", err)
	}

	err = unix.Close(device)
	if err != nil {
		return fmt.Errorf("close %s: %w", h.kvm, err)
	}

	return nil
}

func checkProgram(path string) error {
	const executable = 0o111

	info, err := os.Stat(path) //nolint:gosec // A configured program.
	if err != nil {
		return fmt.Errorf("find the program: %w", err)
	}

	if !info.Mode().IsRegular() || info.Mode()&executable == 0 {
		return fmt.Errorf("%q: %w", path, errNotProgram)
	}

	return nil
}
