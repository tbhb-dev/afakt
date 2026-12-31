// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package folders

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func makeDirectory(path string) error { return errors.Join(os.MkdirAll(path, privateMode)) }

// secure sets the mode of a directory to 0700. It refuses a symbolic link and
// another user's directory.
func secure(path string) error {
	// #nosec G304 -- Open only the configured directory and reject final symlinks.
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("open directory: %w", err)
	}
	defer func() { _ = dir.Close() }()

	info, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("inspect directory: %w", err)
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() {
		return fmt.Errorf("%q must belong to the current user: %w", path, os.ErrPermission)
	}

	if info.Mode().Perm() != privateMode {
		err = dir.Chmod(privateMode)
		if err != nil {
			return fmt.Errorf("secure directory: %w", err)
		}
	}

	return nil
}
