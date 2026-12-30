// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// These requests get and set the attributes of a terminal.
const (
	getLines = unix.TIOCGETA
	setLines = unix.TIOCSETA
)

// procZombie is SZOMB from <sys/proc.h>; x/sys/unix doesn't export it.
const procZombie = 5

// checkChild sends SIGCONT even if the child seems to run: macOS shows a stop just
// before it suspends the child, and a SIGCONT in between gets lost. Then the child stays
// suspended, but shows as running. The SIGCHLD of a stop follows the suspension, so call
// it after each one.
func checkChild(child *os.Process) (bool, error) {
	if child == nil || child.Pid <= 0 {
		return false, fmt.Errorf("check child: %w", unix.EINVAL)
	}

	// Rejecting Pid <= 0 above avoids querying kernel_task (PID 0).
	found, err := unix.SysctlKinfoProcSlice("kern.proc.pid", child.Pid)
	if err != nil {
		return false, fmt.Errorf("process %d: %w", child.Pid, err)
	}

	if len(found) == 0 || found[0].Proc.P_stat == procZombie {
		return true, nil
	}

	err = child.Signal(unix.SIGCONT)
	if errors.Is(err, os.ErrProcessDone) {
		return true, nil
	}

	if err != nil {
		return false, fmt.Errorf("continue child %d: %w", child.Pid, err)
	}

	return false, nil
}
