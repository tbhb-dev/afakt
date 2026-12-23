// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package installation

import (
	"errors"
	"fmt"
	"os"
)

// setLink points link at the folder target in one step, with a rename.
func setLink(link, target string) error {
	next := link + ".next"

	err := os.Remove(next) // A run that stopped half way may have left it.
	if err == nil || errors.Is(err, os.ErrNotExist) {
		err = os.Symlink(target, next)
	}

	if err == nil {
		err = os.Rename(next, link)
	}

	if err != nil {
		return fmt.Errorf("switch %s: %w", link, err)
	}

	return nil
}

// syncFolder puts a folder's entries on the disk.
func syncFolder(folder string) error {
	file, err := os.Open(folder) //nolint:gosec // The installation's own folder.
	if err == nil {
		err = errors.Join(file.Sync(), file.Close())
	}

	if err != nil {
		return fmt.Errorf("sync %s: %w", folder, err)
	}

	return nil
}
