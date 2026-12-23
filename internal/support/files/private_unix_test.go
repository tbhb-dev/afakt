// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/support/files"
)

// A new folder and one that was open both end up closed to other accounts.
func TestMakePrivate(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "state")

	for range 2 {
		err := files.MakePrivate(folder)
		if err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(folder)
		if err != nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		if info.Mode().Perm() != 0o700 {
			t.Errorf("the folder's mode is %v", info.Mode())
		}

		//nolint:gosec // The second round starts with an open folder.
		err = os.Chmod(folder, 0o755)
		if err != nil {
			t.Fatal(err)
		}
	}
}
