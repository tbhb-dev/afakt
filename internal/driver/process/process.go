// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process describes how a host system checks and ends another process. The
// package host picks the driver of the system that a program is built for.
package process

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
)

// ErrGone means that no process with the ID is running: none has it, or the one
// that does has ended and its parent hasn't collected it yet.
var ErrGone = errors.New("process is gone")

// System is what each system's driver offers.
type System interface {
	// Identity tells a running process apart from a later one with the same ID. Its
	// error wraps [ErrGone] if none is running. The function [Identity] checks the
	// ID first.
	Identity(pid int) (string, error)
	// Paused reports whether a signal or a debugger has stopped the process. On
	// Windows, none counts as stopped.
	Paused(ctx context.Context, pid int) bool
	// Terminate asks a process to end. On Windows, it ends the process at once.
	Terminate(target *os.Process) error
	// KillGroup kills the process group that pid leads. One that's gone is a success.
	// Windows returns [errors.ErrUnsupported]. The function [KillGroup] checks the ID
	// first.
	KillGroup(pid int) error
	// Group makes a cancelled command take its children along. It does nothing on
	// Windows.
	Group(command *exec.Cmd)
	// Detach makes command outlive this process and its terminal or console.
	Detach(command *exec.Cmd)
	// Groups reports whether this system can end a process with all its children.
	Groups() bool
	// Signed reports whether the file at path meets an Apple code requirement. Every
	// file meets an empty one. Linux and Windows return [errors.ErrUnsupported].
	Signed(ctx context.Context, path, requirement string) (bool, error)
}

// Identity asks native for the identity of a process, once pid can be one.
func Identity(pid int, native func(pid int) (string, error)) (string, error) {
	// No started process has such an ID. Each system reads one in its own way,
	// and none of those answers means that a process is gone.
	if pid <= 0 {
		return "", fmt.Errorf("process %d: %w", pid, os.ErrInvalid)
	}

	return native(pid)
}

// KillGroup asks native to kill a process group, once pid can lead one.
func KillGroup(pid int, native func(pid int) error) error {
	// Zero and minus one address special signal targets.
	if pid <= 1 || int64(pid) > math.MaxInt32 {
		return fmt.Errorf("process group %d: %w", pid, os.ErrInvalid)
	}

	return native(pid)
}
