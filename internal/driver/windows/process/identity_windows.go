// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/process"
)

// Identity tells a running process apart from a later one with the same ID.
func (System) Identity(pid int) (string, error) {
	//nolint:gosec // A process ID fits in 32 bits.
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid),
	)
	if err != nil {
		// Windows has no process with this ID.
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			err = process.ErrGone
		}

		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	// An ended process stays openable while any program holds a handle to it,
	// and its handle is then signalled.
	event, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	if event == windows.WAIT_OBJECT_0 {
		return "", fmt.Errorf("process %d: %w", pid, process.ErrGone)
	}

	var start, exit, kernel, user windows.Filetime

	err = windows.GetProcessTimes(handle, &start, &exit, &kernel, &user)
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	return fmt.Sprintf("%d %d", pid, start.Nanoseconds()), nil
}
