// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"fmt"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/process"
)

// From <sys/proc.h>.
const (
	zombie  = 5      // SZOMB: ended, and not yet collected by its parent.
	exiting = 0x2000 // P_WEXIT: about to end.
)

// Identity tells a running process apart from a later one with the same ID.
func (System) Identity(pid int) (string, error) {
	// The slice form answers a missing process with no entry. The single form
	// answers EIO, which other failures share.
	found, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	if len(found) == 0 || found[0].Proc.P_stat == zombie {
		return "", fmt.Errorf("process %d: %w", pid, process.ErrGone)
	}

	return fmt.Sprintf("%d %d.%06d", pid,
		found[0].Proc.P_starttime.Sec, found[0].Proc.P_starttime.Usec), nil
}
