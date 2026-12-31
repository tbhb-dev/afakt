// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
)

// skipWhileCallersAreRefused skips a test that needs a protected route of a server.
func skipWhileCallersAreRefused(t *testing.T) {
	t.Helper()

	if !callerstest.Named {
		t.Skip("tbhb-dev/afakt#2500: a server on Windows knows no caller yet")
	}
}

// absolute makes a path that's absolute on Linux and macOS absolute on Windows too, which
// wants a drive.
func absolute(path string) string {
	return filepath.VolumeName(os.TempDir()) + filepath.FromSlash(path)
}
