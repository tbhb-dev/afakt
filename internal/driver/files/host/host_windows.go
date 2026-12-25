// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the files driver of the system that a program is built for.
package host

import (
	"io/fs"

	"go.tbhb.dev/afakt/internal/driver/files"
	system "go.tbhb.dev/afakt/internal/driver/windows/files"
)

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New() files.FS { return system.FS{} }

// Owner doesn't know the user, because nothing on Windows asks for it yet.
func Owner(fs.FileInfo) (int, bool) { return 0, false }
