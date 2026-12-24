// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"fmt"
	"os"
)

// Secure sets the mode of a directory to 0700, when owned says that it belongs
// to the current user. Linux and macOS share it. The flags have to refuse a
// symbolic link and anything but a directory, and only those systems have them.
func Secure(path string, flags int, owned func(os.FileInfo) bool) error {
	// #nosec G304 -- Open only the configured directory and reject final symlinks.
	dir, err := os.OpenFile(path, os.O_RDONLY|flags, 0)
	if err != nil {
		return fmt.Errorf("open directory: %w", err)
	}
	defer func() { _ = dir.Close() }()

	info, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("inspect directory: %w", err)
	}

	if !owned(info) {
		return fmt.Errorf("%q must belong to the current user: %w", path, os.ErrPermission)
	}

	if info.Mode().Perm() != PrivateMode {
		err = dir.Chmod(PrivateMode)
		if err != nil {
			return fmt.Errorf("secure directory: %w", err)
		}
	}

	return nil
}
