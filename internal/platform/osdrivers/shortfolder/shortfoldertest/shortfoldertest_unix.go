// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shortfoldertest

import (
	"os"
	"testing"
)

// Data returns a new folder for a server's data, with a short path.
func Data(t *testing.T) string {
	t.Helper()

	folder, err := create()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}
