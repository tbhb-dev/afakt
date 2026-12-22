// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Detach makes command outlive this process and its console. Call it before the
// start.
func Detach(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.CreationFlags |= windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP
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

// Resume does nothing: no signal stops a process here.
func Resume(*os.Process) error { return nil }
