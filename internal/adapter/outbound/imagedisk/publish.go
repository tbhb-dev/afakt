// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

const partial = ".partial"

// Cache is a folder of image disks.
type Cache struct{ dir string }

// Open makes the folder at dir if it isn't there, and removes the partial files that a run which
// died left behind. A writer holds a lock on the folder, and while one does, Open removes none. The
// folder can be locked on Linux and macOS only.
func Open(dir string) (Cache, error) {
	err := os.MkdirAll(dir, 0o700) //nolint:mnd // Private.
	if err != nil {
		return Cache{}, errors.Join(err)
	}

	held, err := host.New().TryLock(dir, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return Cache{dir}, nil
	}

	if err != nil {
		return Cache{}, errors.Join(err)
	}

	entries, err := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), partial) {
			err = errors.Join(err, os.Remove(filepath.Join(dir, entry.Name())))
		}
	}

	return Cache{dir}, errors.Join(err, held.Unlock())
}

// Publish writes the disk of the layers to name, read-only. It writes under a temporary name in the
// same folder and renames, so two runs at once are safe, and only a whole disk ever has the name.
// While another run cleans the folder, it waits until ctx ends.
func Publish(ctx context.Context, name string, layers ...Layer) error {
	// The layers' files wait next to the disk, because a host's /tmp can be in memory.
	dir := filepath.Dir(name)

	held, err := host.New().WaitLock(ctx, dir, files.Shared)
	if err != nil {
		return errors.Join(err)
	}

	// Closing the folder ends the lock.
	defer func() { _ = held.Unlock() }()

	file, err := os.CreateTemp(dir, "*"+partial)
	if err != nil {
		return errors.Join(err)
	}

	// After the rename there is nothing left here to remove.
	defer func() { _ = os.Remove(file.Name()) }()

	err = Write(file, dir, layers...)
	if err == nil {
		err = errors.Join(file.Chmod(0o400), file.Sync()) //nolint:mnd // Read-only.
	}

	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}

	return errors.Join(os.Rename(file.Name(), name))
}
