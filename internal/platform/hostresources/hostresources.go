// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hostresources measures what this computer has, and what's left of it.
package hostresources

import (
	"errors"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/diskspace"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/memory"
)

// Host is the computer that this program runs on.
type Host struct{}

// Free returns the bytes that the current user can still write to the disk of folder.
func (Host) Free(folder string) (uint64, error) {
	free, err := diskspace.Free(folder)

	return free, errors.Join(err)
}

// TotalMemory returns the computer's memory in bytes.
func (Host) TotalMemory() (uint64, error) {
	total, err := memory.Total()

	return total, errors.Join(err)
}
