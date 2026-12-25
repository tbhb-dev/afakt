// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

const privateDir = 0o700

// FS is the files driver for macOS.
type FS struct{}

// OwnedDir makes folder unless it exists, and refuses one that's a link, that
// another account owns, or that others can open. Its parent must exist.
func (f FS) OwnedDir(folder string) error {
	err := os.Mkdir(folder, privateDir)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("make folder: %w", err)
	}

	return f.CheckOwnedDir(folder)
}

// CheckOwnedDir refuses what [FS.OwnedDir] refuses, and a missing folder. It makes
// and changes nothing.
func (FS) CheckOwnedDir(folder string) error {
	dir, err := unix.Open(folder, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open folder %q: %w", folder, err)
	}
	defer func() { _ = unix.Close(dir) }()

	var stat unix.Stat_t

	err = unix.Fstat(dir, &stat)
	if err != nil {
		return fmt.Errorf("inspect folder %q: %w", folder, err)
	}

	if int(stat.Uid) != os.Geteuid() || os.FileMode(stat.Mode).Perm() != privateDir {
		return fmt.Errorf("%q must belong to you and have mode 0700: %w", folder, os.ErrPermission)
	}

	return nil
}

// MakePrivate makes folder, or closes it to every other account if it exists.
func (FS) MakePrivate(folder string) error {
	//nolint:gosec // A folder needs the search bit.
	return errors.Join(os.MkdirAll(folder, privateDir), os.Chmod(folder, privateDir))
}
