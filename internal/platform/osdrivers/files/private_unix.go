// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

const privateDir = 0o700

func ownedDir(folder string) error {
	err := os.Mkdir(folder, privateDir)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("make folder: %w", err)
	}

	return checkOwnedDir(folder)
}

func checkOwnedDir(folder string) error {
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

// CheckPrivateFile fails unless path is a regular file that only its owner can use,
// which its mode says here. It changes nothing.
func CheckPrivateFile(path string) error {
	info, err := os.Lstat(path)

	switch {
	case err != nil:
		return fmt.Errorf("inspect file: %w", err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s isn't a regular file: %w", path, os.ErrPermission)
	case info.Mode().Perm()&0o077 != 0:
		return fmt.Errorf("others can use %s, which needs mode 0600: %w", path, os.ErrPermission)
	}

	return nil
}

func makePrivate(folder string) error {
	//nolint:gosec // A folder needs the search bit.
	return errors.Join(os.MkdirAll(folder, privateDir), os.Chmod(folder, privateDir))
}

func owner(info os.FileInfo) (int, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}

	return int(stat.Uid), true
}
