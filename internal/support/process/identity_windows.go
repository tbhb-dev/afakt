// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// Identity tells a process apart from a later one with the same ID.
func Identity(pid int) (string, error) {
	//nolint:gosec // A process ID fits in 32 bits.
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_LIMITED_INFORMATION,
		false,
		uint32(pid),
	)
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	var start, exit, kernel, user windows.Filetime

	err = windows.GetProcessTimes(handle, &start, &exit, &kernel, &user)
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	return fmt.Sprintf("%d %d", pid, start.Nanoseconds()), nil
}
