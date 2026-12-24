// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host asks the system that it runs on how much room a disk has.
package host

import "go.tbhb.dev/afakt/internal/driver/windows/diskspace"

// Free returns the bytes that the current user can still write to the disk of folder.
func Free(folder string) (uint64, error) {
	return diskspace.Free(folder) //nolint:wrapcheck // It names the folder.
}
