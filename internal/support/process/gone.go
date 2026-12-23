// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"errors"
	"fmt"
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
