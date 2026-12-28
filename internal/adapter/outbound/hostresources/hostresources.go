// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hostresources measures what this computer has left.
package hostresources

import (
	"errors"

	"go.tbhb.dev/afakt/internal/driver/diskspace"
)

// Host is the computer that this program runs on.
type Host struct{}

// Free returns the bytes that the current user can still write to the disk of folder.
func (Host) Free(folder string) (uint64, error) {
	free, err := diskspace.Free(folder)

	return free, errors.Join(err)
}
