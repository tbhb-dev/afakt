// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host asks the system that it runs on about files.
package host

import (
	"io/fs"

	"go.tbhb.dev/afakt/internal/driver/linux/files"
)

// Owner returns the ID of the user that a file belongs to, if it's known.
func Owner(info fs.FileInfo) (int, bool) { return files.Owner(info) }
