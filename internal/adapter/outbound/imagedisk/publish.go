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
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	partial = ".partial"
	// lockFile stays in the folder, because Windows can't lock the folder itself.
	lockFile = "lock"
)

// Cache is a folder of image disks.
type Cache struct{ dir string }

// Open makes the folder at dir if it isn't there, and removes the partial folders that a run which
// died left behind. A writer holds the folder's lock, and while one does, Open removes none.
func Open(dir string) (Cache, error) {
	name := filepath.Join(dir, lockFile)

	err := errors.Join(os.MkdirAll(dir, 0o700), atomicfile.Create(name)) //nolint:mnd // Private.
	if err != nil {
		return Cache{}, errors.Join(err)
	}

	held, err := host.New().TryLock(name, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return Cache{dir}, nil
	}

	if err != nil {
		return Cache{}, errors.Join(err)
	}

	entries, err := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), partial) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(dir, entry.Name())))
		}
	}

	return Cache{dir}, errors.Join(err, held.Unlock())
}

// Publish writes the disk of the layers to name, read-only. It builds in a temporary folder beside
// the disk and renames, so two runs at once are safe, and only a whole disk ever has the name.
// While another run cleans the folder, it waits until ctx ends.
func Publish(ctx context.Context, name string, layers ...Layer) error {
	// The layers' files wait next to the disk, because a host's /tmp can be in memory.
	dir := filepath.Dir(name)

	lock := filepath.Join(dir, lockFile)

	err := atomicfile.Create(lock)
	if err != nil {
		return errors.Join(err)
	}

	held, err := host.New().WaitLock(ctx, lock, files.Shared)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = held.Unlock() }()

	build, err := os.MkdirTemp(dir, "*"+partial)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = os.RemoveAll(build) }()

	file, err := os.CreateTemp(build, "disk-*")
	if err != nil {
		return errors.Join(err)
	}

	err = Write(file, build, layers...)
	if err == nil {
		err = errors.Join(file.Chmod(0o400), file.Sync()) //nolint:mnd // Read-only.
	}

	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}

	err = os.Rename(file.Name(), name)
	// Windows refuses to replace another run's read-only disk.
	if errors.Is(err, os.ErrPermission) {
		info, statErr := os.Stat(name)
		if statErr == nil && info.Mode().IsRegular() {
			return nil
		}
	}

	return errors.Join(err)
}
