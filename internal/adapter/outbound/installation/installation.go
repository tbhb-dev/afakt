// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package installation keeps afakt's installed versions side by side, each in
// its own folder under versions/ in one root folder.
package installation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"go.tbhb.dev/afakt/internal/support/files"
)

const (
	folderMode = 0o700
	// A folder of a run that stopped half way has this prefix.
	adding    = ".new-"
	windowsOS = "windows"
)

var (
	// ErrForeign reports a file or a link that isn't the installation's own.
	ErrForeign = errors.New("not made by afaktup, so it stays untouched")

	errVersion = errors.New("not a version name")

	// A version names a folder. Windows drops a trailing dot.
	versionName = regexp.MustCompile(`^[0-9A-Za-z]([0-9A-Za-z.+_-]{0,98}[0-9A-Za-z_-])?$`)
)

// Installation is the versions of one user.
type Installation struct{ root string }

// New returns the installation under root, an absolute folder.
func New(root string) Installation { return Installation{root: root} }

// Add unpacks a verified bundle into the version's own folder, which appears
// complete or not at all. For an installed version, it restores what's missing or
// changed. One run adds at a time.
func (i Installation) Add(version string, archive io.Reader) (err error) {
	if !versionName.MatchString(version) {
		return fmt.Errorf("%q: %w", version, errVersion)
	}

	versions, lockFile := filepath.Join(i.root, "versions"), filepath.Join(i.root, "lock")

	err = errors.Join(os.MkdirAll(versions, folderMode), files.Create(lockFile))
	if err != nil {
		return fmt.Errorf("prepare %s: %w", i.root, err)
	}

	lock, err := files.WaitLock(lockFile, files.Exclusive)
	if err != nil {
		return fmt.Errorf("lock %s: %w", i.root, err)
	}

	defer func() { err = errors.Join(err, lock.Unlock()) }()

	// Only the holder of the lock unpacks, so no leftover is in use.
	leftovers, err := filepath.Glob(filepath.Join(versions, adding+"*"))
	for _, leftover := range leftovers {
		err = errors.Join(err, os.RemoveAll(leftover))
	}

	if err != nil {
		return fmt.Errorf("remove leftovers: %w", err)
	}

	staging, err := os.MkdirTemp(versions, adding)
	if err != nil {
		return fmt.Errorf("add %s: %w", version, err)
	}

	defer func() { _ = os.RemoveAll(staging) }() // It's gone after a rename.

	err = unpack(archive, staging)
	if err == nil {
		err = install(staging, filepath.Join(versions, version))
	}

	if err != nil {
		return fmt.Errorf("add %s: %w", version, err)
	}

	return nil
}

// install puts an unpacked bundle in place, or repairs the folder that's there.
func install(staging, folder string) error {
	info, err := os.Lstat(folder)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return errors.Join(os.Rename(staging, folder), syncFolder(filepath.Dir(folder)))
	case err == nil && info.IsDir():
		return repair(staging, folder)
	default:
		return fmt.Errorf("%s: %w", folder, errors.Join(ErrForeign, err))
	}
}
