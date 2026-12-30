// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package diskspace says how much room a disk has.
package diskspace

// Free returns the bytes that the current user can still write to the disk of folder.
func Free(folder string) (uint64, error) {
	return free(folder)
}
