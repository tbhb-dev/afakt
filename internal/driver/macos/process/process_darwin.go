// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process identifies, ends and checks processes on macOS hosts.
package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/process"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// System is the process driver for macOS.
type System struct{}

// Detach makes command outlive this process and its terminal. Call it before
// the start.
func (System) Detach(command *exec.Cmd) {
	attrs := attributes(command)
	attrs.Setsid = true
	// The new session leads its own group, and setpgid on it fails.
	attrs.Setpgid = false
}

// Group makes a cancelled command take its children along. Call it before the
// start of a command that has a context.
func (s System) Group(command *exec.Cmd) {
	attrs := attributes(command)
	attrs.Setpgid = !attrs.Setsid
	command.Cancel = func() error { return process.KillGroup(command.Process.Pid, s.KillGroup) }
}

// KillGroup kills the process group that pid leads. One that's gone is a success. macOS refuses
// a signal to a group whose processes have all ended, until somebody has collected them.
func (System) KillGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.EPERM) && allEnded(pid) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("kill process group %d: %w", pid, err)
	}

	return nil
}

// allEnded reports whether no process of the group still runs.
func allEnded(group int) bool {
	members, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)

	return err == nil && !slices.ContainsFunc(members, func(member unix.KinfoProc) bool {
		return member.Proc.P_stat != zombie && member.Proc.P_flag&exiting == 0
	})
}

// Terminate asks the process to end. It may refuse, or take its time.
func (System) Terminate(target *os.Process) error {
	err := target.Signal(syscall.SIGTERM)
	if err != nil {
		return fmt.Errorf("terminate process %d: %w", target.Pid, err)
	}

	return nil
}

// Groups reports that this system can end a process group.
func (System) Groups() bool { return true }

func attributes(command *exec.Cmd) *syscall.SysProcAttr {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	return command.SysProcAttr
}

// Paused reports whether a signal or a debugger has stopped the process.
func (System) Paused(ctx context.Context, pid int) bool {
	//nolint:gosec // The process ID is a number, so ps gets no option.
	state, err := exec.CommandContext(ctx, "ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()

	return err == nil && bytes.ContainsAny(state, "TtX")
}
