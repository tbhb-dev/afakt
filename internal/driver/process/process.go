// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process describes how a host system checks and ends another process. The
// package host picks the driver of the system that a program is built for.
package process

import (
	"errors"
	"fmt"
	"math"
	"os"
)

// ErrGone means that no process with the ID is running: none has it, or the one
// that does has ended and its parent hasn't collected it yet.
var ErrGone = errors.New("process is gone")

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
