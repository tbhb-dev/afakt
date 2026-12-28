// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package diskspace

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func free(folder string) (uint64, error) {
	var disk unix.Statfs_t

	err := unix.Statfs(folder, &disk)
	if err != nil {
		return 0, fmt.Errorf("statfs %q: %w", folder, err)
	}

	// The size of a block is signed on Linux.
	return disk.Bavail * uint64(max(disk.Bsize, 0)), nil
}
