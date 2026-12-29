// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import (
	"errors"
	"fmt"
	"os"
)

// SyncFolder writes the names in a folder to the disk, so that a new or renamed
// file is still there after the computer loses power.
func SyncFolder(path string) error {
	folder, err := os.Open(path) //nolint:gosec // The caller chose its own folder.
	if err != nil {
		return fmt.Errorf("sync the folder: %w", err)
	}

	err = errors.Join(folder.Sync(), folder.Close())
	if err != nil {
		return fmt.Errorf("sync the folder %s: %w", path, err)
	}

	return nil
}
