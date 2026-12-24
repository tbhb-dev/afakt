// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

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

func TestOwnedDir(t *testing.T) {
	t.Parallel()

	dir, link := filepath.Join(t.TempDir(), "afakt"), filepath.Join(t.TempDir(), "link")

	err := errors.Join(files.OwnedDir(dir), os.Symlink(dir, link))
	if err != nil || files.OwnedDir(link) == nil {
		t.Fatal("expected refusal of a symbolic link", err)
	}

	if !errors.Is(files.OwnedDir(filepath.Join(dir, "no", "parent")), os.ErrNotExist) {
		t.Fatal("expected a folder without a parent to fail")
	}

	// Only the file system's own description says what's allocated.
	described, err := fs.Stat(fstest.MapFS{"disk": {}}, "disk")
	if err != nil || files.Used(described) != 0 {
		t.Fatal("expected no use for a file without a description", err)
	}

	//nolint:gosec // Check that a directory open to others fails.
	err = os.Chmod(dir, 0o755)
	if err != nil || !errors.Is(files.OwnedDir(dir), os.ErrPermission) {
		t.Fatal("expected refusal of a shared directory", err)
	}
}
