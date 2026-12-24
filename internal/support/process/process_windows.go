// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Detach makes command outlive this process and its console. Call it before the
// start.
//
// It also takes the child out of this process's job object, which may end its
// processes when it closes. A job that forbids that makes the start fail with an
// error that wraps os.ErrPermission, so no child runs that the caller wrongly
// takes for detached. The command can't start again: to run the child attached,
// build another without Detach. In nested jobs, Windows takes the child only out
// of those below the first one that forbids it, and reports no error for the
// rest.
func Detach(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.CreationFlags |= windows.DETACHED_PROCESS |
		windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB
}

// Terminate ends the process at once. Windows can't ask a process that has no
// console.
func Terminate(target *os.Process) error {
	err := target.Kill()
	if err != nil {
		return fmt.Errorf("end process %d: %w", target.Pid, err)
	}

	return nil
}

// Group does nothing: ending a command here leaves the ones that it started. Give
// it a job object before a command on Windows starts others.
func Group(*exec.Cmd) {}

func killGroup(pid int) error {
	return fmt.Errorf("kill process group %d: %w", pid, errors.ErrUnsupported)
}
