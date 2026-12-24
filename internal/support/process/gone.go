// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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

// Identity tells a process apart from a later one with the same ID. The error
// wraps ErrGone if no process with the ID is running.
func Identity(pid int) (string, error) {
	// No started process has such an ID. Each system reads one in its own way,
	// and none of those answers means that a process is gone.
	if pid <= 0 {
		return "", fmt.Errorf("process %d: %w", pid, os.ErrInvalid)
	}

	return identity(pid)
}

// KillGroup sends SIGKILL to the process group led by pid on Unix. It treats a
// group that is already gone as success, rejects invalid PIDs with os.ErrInvalid,
// and returns errors.ErrUnsupported on Windows.
func KillGroup(pid int) error {
	err := validGroupPID(pid)
	if err != nil {
		return err
	}

	return killGroup(pid)
}

func validGroupPID(pid int) error {
	// Zero and minus one address special signal targets.
	if pid <= 1 || int64(pid) > math.MaxInt32 {
		return fmt.Errorf("process group %d: %w", pid, os.ErrInvalid)
	}

	return nil
}
