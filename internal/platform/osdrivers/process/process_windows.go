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

// Ctrl-Break reaches only a process group on the sender's console.
func interruptible(command *exec.Cmd) {
	// x/sys doesn't have this one. It fails when this program has a console already,
	// which is what the child needs.
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole").Call()

	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.CreationFlags |= windows.CREATE_NEW_PROCESS_GROUP
}

func interrupt(target *os.Process) error {
	err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(target.Pid))
	if err != nil {
		return fmt.Errorf("interrupt process %d: %w", target.Pid, err)
	}

	return nil
}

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

// Windows has no state for a paused process.
func paused(context.Context, int) bool { return false }
