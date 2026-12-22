// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Detach makes command outlive this process and its terminal. Call it before
// the start.
func Detach(command *exec.Cmd) {
	attrs := attributes(command)
	attrs.Setsid = true
	// The new session leads its own group, and setpgid on it fails.
	attrs.Setpgid = false
}

// Group makes a cancelled command take its children along. Call it before the
// start of a command that has a context.
func Group(command *exec.Cmd) {
	attrs := attributes(command)
	attrs.Setpgid = !attrs.Setsid
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
}

// Terminate asks the process to end. It may refuse, or take its time.
func Terminate(target *os.Process) error {
	err := target.Signal(syscall.SIGTERM)
	if err != nil {
		return fmt.Errorf("terminate process %d: %w", target.Pid, err)
	}

	return nil
}

// Resume continues a process that a signal stopped.
func Resume(target *os.Process) error {
	err := target.Signal(syscall.SIGCONT)
	if err != nil {
		return fmt.Errorf("resume process %d: %w", target.Pid, err)
	}

	return nil
}

func attributes(command *exec.Cmd) *syscall.SysProcAttr {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	return command.SysProcAttr
}
