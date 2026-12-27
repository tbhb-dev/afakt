// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package installation keeps the installed versions of afakt side by side. Links
// say which version runs, and versions that nothing uses go away.
package installation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/domain/release"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/program"
)

const (
	// A program knows the names of these folders, too. See [program.Hold].
	versions, staging = "versions", "staging"

	pollLock = 200 * time.Millisecond
)

// Installation is the installed programs of one user. Hold its [Installation.Lock]
// while you call a method that changes something.
type Installation struct {
	programs.Folders

	driver programs.Driver
}

// New returns the installation in folders, which may be missing.
func New(folders programs.Folders, driver programs.Driver) Installation {
	return Installation{Folders: folders, driver: driver}
}

// lock is held until its Unlock.
type lock struct{ held files.Lock }

func (l lock) Unlock(context.Context) { _ = l.held.Unlock() }

// Lock waits until no other afaktup changes the installation, or until ctx ends. It
// tells notices once if it has to wait.
//
//nolint:ireturn // The use case names the interface of a held lock.
func (i Installation) Lock(ctx context.Context, notices update.Notices) (update.Lock, error) {
	path := filepath.Join(i.Root, "lock")

	err := errors.Join(host.New().MakePrivate(i.Root), atomicfile.Create(path))
	if err != nil {
		return nil, fmt.Errorf("prepare %q: %w", i.Root, err)
	}

	for first := true; ; first = false {
		held, err := host.New().TryLock(path, files.Exclusive)
		if err == nil {
			return lock{held}, nil
		}

		if !errors.Is(err, files.ErrLocked) {
			return nil, fmt.Errorf("lock %q: %w", i.Root, err)
		}

		if first {
			notices.Waiting(ctx)
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("another afaktup is still running: %w", ctx.Err())
		case <-time.After(pollLock):
		}
	}
}

// State returns the folder of what afaktup remembers, which may be missing.
func (i Installation) State() string { return filepath.Join(i.Root, "state") }

// ReleasesDir returns the folder of the signed list's metadata, which may be missing.
func (i Installation) ReleasesDir() string { return filepath.Join(i.State(), "releases") }

// TrustDir returns the folder of Sigstore's trusted root, which may be missing.
func (i Installation) TrustDir() string { return filepath.Join(i.State(), "sigstore") }

// Folder returns the place of version, installed or not.
func (i Installation) Folder(version string) string {
	return filepath.Join(i.Root, versions, version)
}

// Has reports whether version is installed.
func (i Installation) Has(_ context.Context, version string) (bool, error) {
	if version == "" {
		return false, nil
	}

	info, err := os.Lstat(i.Folder(version))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("find installed version: %w", err)
	}

	return info.IsDir(), nil
}

// Clean empties the staging folder, and removes each version that no link leads to
// and no program runs from, apart from next. A version without its lock file stays,
// because a program may run from it all the same. The error then names its folder.
// An error concerns only leftovers and old versions, so an update that came before
// is still complete.
func (i Installation) Clean(_ context.Context, next string) error {
	_, err := i.emptyStaging()

	return errors.Join(err, i.clean(next))
}

// emptyStaging returns an empty folder for files that aren't installed yet. It's on
// the file system of the versions. Files that a stopped run left there are gone.
func (i Installation) emptyStaging() (string, error) {
	folder := filepath.Join(i.Root, staging)

	err := errors.Join(os.RemoveAll(folder), host.New().MakePrivate(folder))
	if err != nil {
		return "", fmt.Errorf("empty %q: %w", folder, err)
	}

	return folder, nil
}

func (i Installation) clean(next string) error {
	// Keep the named versions even if moving the home folder broke the links.
	current, currentErr := i.Linked(release.Current)
	updater, updaterErr := i.Linked(release.Updater)

	entries, err := os.ReadDir(filepath.Join(i.Root, versions))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}

	err = errors.Join(currentErr, updaterErr, err)
	if err != nil {
		return fmt.Errorf("find unused versions: %w", err)
	}

	used := []string{current, updater, next}

	for _, entry := range entries {
		if entry.IsDir() && !slices.Contains(used, entry.Name()) {
			err = errors.Join(err, i.remove(entry.Name()))
		}
	}

	return err
}

// remove deletes version unless a program runs from it. The folder first moves to
// the name that [program.Hold] refuses. The lock lasts until the files are gone, so
// no program can start from them.
func (i Installation) remove(version string) error {
	folder := i.Folder(version)

	lock, err := host.New().TryLock(filepath.Join(folder, program.InUse), files.Exclusive)

	switch {
	case errors.Is(err, files.ErrLocked):
		return nil
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("keep %q, run \"afaktup install\" to repair it: %w", folder, err)
	case err != nil:
		return fmt.Errorf("remove %q: %w", folder, err)
	}

	away := filepath.Join(i.Root, staging, program.Removed+version)

	// A cleanup that stopped may have left the same version there.
	err = errors.Join(host.New().MakePrivate(filepath.Dir(away)), os.RemoveAll(away))
	if err == nil {
		err = os.Rename(folder, away)
	}

	if err == nil {
		err = os.RemoveAll(away)
	}

	err = errors.Join(err, lock.Unlock())
	if err != nil {
		return fmt.Errorf("remove %q: %w", folder, err)
	}

	return nil
}
