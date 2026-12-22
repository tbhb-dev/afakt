// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// Identity tells a process apart from a later one with the same ID.
func Identity(pid int) (string, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	start := info.Proc.P_starttime

	return fmt.Sprintf("%d %d.%06d", pid, start.Sec, start.Usec), nil
}
