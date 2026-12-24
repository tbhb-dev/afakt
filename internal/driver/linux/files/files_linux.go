// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files asks about files on Linux hosts.
package files

import (
	"io/fs"
	"syscall"
)

// Owner returns the ID of the user that a file belongs to, if it's known.
func Owner(info fs.FileInfo) (int, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}

	return int(stat.Uid), true
}
