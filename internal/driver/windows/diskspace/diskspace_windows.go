// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package diskspace asks how much room a disk has on Windows hosts.
package diskspace

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// Free returns the bytes that the current user can still write to the disk of folder.
func Free(folder string) (uint64, error) {
	name, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, fmt.Errorf("folder %q: %w", folder, err)
	}

	var free uint64

	err = windows.GetDiskFreeSpaceEx(name, &free, nil, nil)
	if err != nil {
		return 0, fmt.Errorf("GetDiskFreeSpaceEx %q: %w", folder, err)
	}

	return free, nil
}
