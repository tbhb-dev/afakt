// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const groups = false

func detach(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.CreationFlags |= windows.DETACHED_PROCESS |
		windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB
}

// Windows can't ask a process that has no console.
func terminate(target *os.Process) error {
	err := target.Kill()
	if err != nil {
		return fmt.Errorf("end process %d: %w", target.Pid, err)
	}

	return nil
}

// Ending a command here leaves the ones that it started. Give it a job object before a
// command on Windows starts others.
func group(*exec.Cmd) {}

// Windows has no process groups to signal.
func killGroup(pid int) error {
	return fmt.Errorf("kill process group %d: %w", pid, errors.ErrUnsupported)
}

// No caller checks Windows signatures yet.
func signed(_ context.Context, path, _ string) (bool, error) {
	return false, fmt.Errorf("check the signature of %q: %w", path, errors.ErrUnsupported)
}

// Windows has no state for a paused process.
func paused(context.Context, int) bool { return false }
