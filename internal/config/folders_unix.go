// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package config

import (
	"fmt"
	"os"
	"syscall"
)

func checkDirectory(path string) error {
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

		fmt.Fprintf(os.Stderr, "afakt: changed permissions on %q to 0700\n", path)
	}

	return nil
}
