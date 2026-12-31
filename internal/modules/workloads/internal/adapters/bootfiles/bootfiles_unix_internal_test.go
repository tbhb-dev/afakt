// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package bootfiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyTheUserReadsTheInitrd(t *testing.T) {
	t.Parallel()

	_, guest := credentials(t)
	folder := t.TempDir()
	target := filepath.Join(folder, "initrd.signed")

	check(t, guest.WriteInitrd(file(t, folder, "initrd", []byte("image")), target))

	if mode := must(os.Stat(target)).Mode(); mode.Perm() != 0o600 {
		t.Errorf("mode %v", mode)
	}
}

// failed reports whether err has the failure of the operation op.
func failed(err error, op string) bool {
	return err != nil && strings.Contains(err.Error(), op+" ")
}

func TestDiscardInitrdFails(t *testing.T) {
	t.Parallel()

	// An empty folder can't be truncated, but it can be removed.
	empty := filepath.Join(t.TempDir(), "empty")
	check(t, os.Mkdir(empty, 0o700))

	err := DiscardInitrd(empty)
	if !failed(err, "truncate") || failed(err, "remove") {
		t.Errorf("truncation: %v", err)
	}

	gone(t, empty)

	if os.Geteuid() == 0 {
		t.Skip("root removes files from any folder")
	}

	// A file in a folder without write permission can only be truncated.
	locked := t.TempDir()
	path := file(t, locked, "initrd", []byte("key"))
	check(t, os.Chmod(locked, 0o500))                       //nolint:gosec // A folder.
	t.Cleanup(func() { check(t, os.Chmod(locked, 0o700)) }) //nolint:gosec // A folder.

	err = DiscardInitrd(path)
	if !errors.Is(err, fs.ErrPermission) || !failed(err, "remove") || failed(err, "truncate") {
		t.Errorf("removal: %v", err)
	}

	if size := must(os.Stat(path)).Size(); size != 0 {
		t.Errorf("%d bytes left", size)
	}
}
