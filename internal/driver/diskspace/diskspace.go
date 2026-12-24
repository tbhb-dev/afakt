// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package diskspace says how much room a disk has. Each system has its driver in
// internal/driver/<system>/diskspace.
package diskspace

import "go.tbhb.dev/afakt/internal/driver/diskspace/host"

// Free returns the bytes that the current user can still write to the disk of folder.
func Free(folder string) (uint64, error) {
	return host.Free(folder) //nolint:wrapcheck // It names the folder.
}
