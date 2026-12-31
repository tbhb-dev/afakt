// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder"
)

// ShortFolder makes a folder whose path is short enough for a Unix socket in it, with a
// name that starts with prefix. t.TempDir is too long for one under Bazel. The caller
// removes it.
//
// On Linux and macOS, the folder is in /tmp. Windows has no such folder, so it's in the
// temporary folder, or else in the nearest folder above that which is short enough.
func ShortFolder(prefix string) (string, error) {
	return os.MkdirTemp(shortfolder.Parent(os.TempDir(), prefix), prefix)
}
