// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/linux/files"
)

// A new folder and one that was open both end up closed to other accounts.
func TestMakePrivate(t *testing.T) {
	t.Parallel()

	var driver files.FS

	folder := filepath.Join(t.TempDir(), "state")

	for range 2 {
		err := driver.MakePrivate(folder)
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

	var driver files.FS

	dir, link := filepath.Join(t.TempDir(), "afakt"), filepath.Join(t.TempDir(), "link")

	missing := driver.CheckOwnedDir(dir)

	_, err := os.Lstat(dir)
	if !errors.Is(missing, os.ErrNotExist) || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expected refusal of a missing folder, which stays missing", missing, err)
	}

	err = errors.Join(driver.OwnedDir(dir), os.Symlink(dir, link))

	orphan := driver.OwnedDir(filepath.Join(dir, "no", "parent"))
	if err != nil || driver.OwnedDir(link) == nil || !errors.Is(orphan, os.ErrNotExist) {
		t.Fatal("expected refusal of a symbolic link and of a missing parent", err, orphan)
	}

	//nolint:gosec // Check that a directory open to others fails.
	err = os.Chmod(dir, 0o755)
	if err != nil || !errors.Is(driver.OwnedDir(dir), os.ErrPermission) {
		t.Fatal("expected refusal of a shared directory", err)
	}
}
