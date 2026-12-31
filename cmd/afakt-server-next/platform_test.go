// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"
	"path/filepath"

)

// absolute makes a path that's absolute on Linux and macOS absolute on Windows too, which
// wants a drive.
func absolute(path string) string {
	return filepath.VolumeName(os.TempDir()) + filepath.FromSlash(path)
}
