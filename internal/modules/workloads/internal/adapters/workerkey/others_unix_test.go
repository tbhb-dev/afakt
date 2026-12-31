// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package workerkey_test

import (
	"os"
	"testing"
)

// letOthersRead gives every user of the computer the right to read path.
func letOthersRead(t *testing.T, path string) {
	t.Helper()

	err := os.Chmod(path, 0o644)
	if err != nil {
		t.Fatal(err)
	}
}
