// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shortfoldertest

import "testing"

// Data returns a new folder for a server's data. Its path is short where TMPDIR is /tmp.
func Data(t *testing.T) string {
	t.Helper()

	return t.TempDir()
}
