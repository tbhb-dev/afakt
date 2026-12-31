// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"os"
	"path/filepath"
	"runtime"
)

// The longest folder of ShortFolder on Windows, with its prefix: a socket's path has 107
// bytes there, less up to 10 digits of the folder's name and `\server.sock`.
const longestWindowsFolder = 84

// ShortFolder makes a folder whose path is short enough for a Unix socket in it, with a
// name that starts with prefix. t.TempDir is too long for one under Bazel. The caller
// removes it.
//
// On Linux and macOS, the folder is in /tmp. Windows has no such folder, so it's in the
// temporary folder, or else in the nearest folder above that which is short enough.
func ShortFolder(prefix string) (string, error) {
	return os.MkdirTemp(shortParent(runtime.GOOS, os.TempDir(), prefix), prefix)
}

// shortParent returns where ShortFolder makes its folder on the system with this name,
// whose temporary folder is temporary.
func shortParent(system, temporary, prefix string) string {
	if system != "windows" {
		return "/tmp"
	}

	folder := temporary
	for len(filepath.Join(folder, prefix)) > longestWindowsFolder && filepath.Dir(folder) != folder {
		folder = filepath.Dir(folder)
	}

	return folder
}
