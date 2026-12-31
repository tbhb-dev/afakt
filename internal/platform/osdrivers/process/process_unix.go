// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const groups = true

func detach(command *exec.Cmd) {
	attrs := attributes(command)
	attrs.Setsid = true
	// The new session leads its own group, and setpgid on it fails.
	attrs.Setpgid = false
}

func group(command *exec.Cmd) {
	attrs := attributes(command)
	attrs.Setpgid = !attrs.Setsid
	command.Cancel = func() error { return killGroup(command.Process.Pid) }
}

func start(command *exec.Cmd) error { return errors.Join(command.Start()) }

func killGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.EPERM) && allEnded(pid) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("kill process group %d: %w", pid, err)
	}

	return nil
}

func terminate(target *os.Process) error {
	err := target.Signal(syscall.SIGTERM)
	if err != nil {
		return fmt.Errorf("terminate process %d: %w", target.Pid, err)
	}

	return nil
}

func interrupt(target *os.Process) error {
	err := target.Signal(os.Interrupt)
	if err != nil {
		return fmt.Errorf("interrupt process %d: %w", target.Pid, err)
	}

	return nil
}

// Every process takes a signal.
func interruptible(*exec.Cmd) {}

func attributes(command *exec.Cmd) *syscall.SysProcAttr {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	return command.SysProcAttr
}

func paused(ctx context.Context, pid int) bool {
	//nolint:gosec // The process ID is a number, so ps gets no option.
	state, err := exec.CommandContext(ctx, "ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()

	return err == nil && bytes.ContainsAny(state, "TtX")
}

// Unelevated stands for a token, which these systems don't have.
type Unelevated struct{}

// IsElevated is false: only Windows has elevated tokens, so root doesn't count.
func (Unelevated) IsElevated() bool { return false }

// Self returns this process's token.
func Self() Unelevated { return Unelevated{} }
