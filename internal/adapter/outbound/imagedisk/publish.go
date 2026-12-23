// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

import (
	"errors"
	"os"
	"path/filepath"
)

const diskMode = 0o400 // Nothing changes a disk.

// Publish writes the disk of the layers to name, read-only. It writes under a temporary name in the
// same folder and renames, so two runs at once are safe, and only a whole disk ever has the name.
func Publish(name string, layers ...Layer) error {
	// The layers' files wait next to the disk, because a host's /tmp can be in memory.
	dir := filepath.Dir(name)

	file, err := os.CreateTemp(dir, "*.partial")
	if err != nil {
		return errors.Join(err)
	}

	// After the rename there is nothing left here to remove.
	defer func() { _ = os.Remove(file.Name()) }()

	err = Write(file, dir, layers...)
	if err == nil {
		err = errors.Join(file.Chmod(diskMode), file.Sync())
	}

	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}

	return errors.Join(os.Rename(file.Name(), name))
}
