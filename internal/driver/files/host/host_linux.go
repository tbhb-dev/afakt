// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the files driver of the system that a program is built for.
package host

import (
	"io/fs"

	"go.tbhb.dev/afakt/internal/driver/files"
	system "go.tbhb.dev/afakt/internal/driver/linux/files"
)

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New() files.FS { return system.FS{} }

// Owner returns the ID of the user that a file belongs to, if it's known.
func Owner(info fs.FileInfo) (int, bool) { return system.Owner(info) }
