// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package diskspace asks how much room a disk has on Linux hosts.
package diskspace

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// Free returns the bytes that the current user can still write to the disk of folder.
func Free(folder string) (uint64, error) {
	var disk unix.Statfs_t

	err := unix.Statfs(folder, &disk)
	if err != nil {
		return 0, fmt.Errorf("statfs %q: %w", folder, err)
	}

	return disk.Bavail * uint64(disk.Bsize), nil //nolint:gosec // The kernel gives a positive size.
}
