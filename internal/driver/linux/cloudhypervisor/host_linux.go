// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// ErrUnavailable reports what a host lacks to run a VM.
var ErrUnavailable = errors.New("cloud-hypervisor is unavailable")

var errNotProgram = errors.New("not an executable file")

// host is what a VM needs from this system, besides the two programs.
type host struct {
	kvm     string
	sandbox func(context.Context) error
}

// check names the first thing that is missing, and how to fix it. It changes
// nothing.
func (h host) check(ctx context.Context, program, launcher string) error {
	missing := func(what string, err error) error {
		return fmt.Errorf("%w: %s: %w", ErrUnavailable, what, err)
	}

	err := checkProgram(program)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return missing(
			"cloud-hypervisor is missing beside afakt-workload: install the release again",
			err,
		)
	case err != nil:
		return missing("check cloud-hypervisor beside afakt-workload", err)
	}

	err = checkProgram(launcher)
	if err != nil {
		return missing("install afakt-workload", err)
	}

	// Its error says what to do.
	err = h.sandbox(ctx)
	if ctx.Err() != nil {
		return fmt.Errorf("check the host: %w", ctx.Err())
	}

	if err != nil {
		return missing("the sandbox can't run", err)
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

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("find the program: %w", err)
	}

	if !info.Mode().IsRegular() || info.Mode()&executable == 0 {
		return fmt.Errorf("%q: %w", path, errNotProgram)
	}

	return nil
}
