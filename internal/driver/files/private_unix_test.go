// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/files"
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

	missing := files.CheckOwnedDir(dir)

	_, err := os.Lstat(dir)
	if !errors.Is(missing, os.ErrNotExist) || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expected refusal of a missing folder, which stays missing", missing, err)
	}

	err = errors.Join(files.OwnedDir(dir), os.Symlink(dir, link))

	orphan := files.OwnedDir(filepath.Join(dir, "no", "parent"))
	if err != nil || files.OwnedDir(link) == nil || !errors.Is(orphan, os.ErrNotExist) {
		t.Fatal("expected refusal of a symbolic link and of a missing parent", err, orphan)
	}

	//nolint:gosec // Check that a directory open to others fails.
	err = os.Chmod(dir, 0o755)
	if err != nil || !errors.Is(files.OwnedDir(dir), os.ErrPermission) {
		t.Fatal("expected refusal of a shared directory", err)
	}
}

// MakePrivate follows a link and closes the folder behind it. CheckOwnedDir refuses
// the link, and it changes no mode.
func TestLinkedPrivateModes(t *testing.T) {
	t.Parallel()

	dir, link := filepath.Join(t.TempDir(), "afakt"), filepath.Join(t.TempDir(), "link")

	err := errors.Join(
		os.Mkdir(dir, 0o750),
		os.Chmod(dir, 0o750), //nolint:gosec // Mkdir would subtract the umask here.
		os.Symlink(dir, link),
	)
	if err != nil {
		t.Fatal(err)
	}

	mode := func() os.FileMode {
		t.Helper()

		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}

		return info.Mode().Perm()
	}

	linked, open := files.CheckOwnedDir(link), files.CheckOwnedDir(dir)
	if linked == nil || !errors.Is(open, os.ErrPermission) || mode() != 0o750 {
		t.Errorf("CheckOwnedDir: link %v, open folder %v, mode %v", linked, open, mode())
	}

	err = files.MakePrivate(link)
	if err != nil || mode() != 0o700 {
		t.Errorf("MakePrivate through a link: %v, mode %v", err, mode())
	}

	// The file has the folder's mode, so only its type is wrong.
	file := filepath.Join(t.TempDir(), "file")

	err = errors.Join(files.CheckOwnedDir(dir), os.WriteFile(file, nil, mode()))
	if err != nil || files.CheckOwnedDir(file) == nil {
		t.Errorf("CheckOwnedDir refuses a private folder, or accepts a file: %v", err)
	}
}

// Only the bits for users outside the owner and the group count.
func TestOpenToOthers(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "file")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		mode os.FileMode
		open bool
	}{{0o600, false}, {0o400, false}, {0o660, false}, {0o601, false}, {0o602, true}, {0o604, true}} {
		err = os.Chmod(path, test.mode)
		if err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(path)
		if err != nil || info == nil {
			t.Fatal(err)

			return // for nilaway, which doesn't see that Fatal ends the test
		}

		if files.OpenToOthers(info) != test.open {
			t.Errorf("mode %o: open to others %t, want %t", test.mode, !test.open, test.open)
		}
	}
}
