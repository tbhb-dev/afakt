// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package atomicfile makes and replaces files so that no reader sees half of one.
package atomicfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const private = 0o600

// Create ensures that a lock file exists at path. It leaves an existing one as is.
func Create(path string) error {
	// An exclusive create never opens an existing file, which might be locked.
	//nolint:gosec // The caller chose its own folder.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, private)
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	if err == nil {
		err = file.Close()
	}

	return wrap("create the lock", err)
}

// Place moves the file at from to the unused name to, on the same file system. It
// returns [os.ErrExist] and keeps both files when to is taken.
func Place(from, to string) error {
	err := os.Link(from, to) // Unlike a rename, a link never replaces.
	if err == nil {
		err = os.Remove(from)
	}

	return wrap("place", err)
}

// Replace writes data to path. A reader sees the old file or the whole new one. On
// Linux and macOS, only this account can read it. On Windows, it gets the rights of
// its folder, which driver/files can close. The name of the temporary file starts
// with a dot and has no known ending, so launchd and systemd never load one that a
// crash left behind.
func Replace(path string, data []byte) error {
	// CreateTemp makes a private file, except on Windows.
	file, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return wrap("replace", err)
	}

	defer func() { _ = os.Remove(file.Name()) }() // Nothing is left after the rename.

	_, written := file.Write(data)

	err = errors.Join(written, file.Sync(), file.Close())
	if err == nil {
		err = os.Rename(file.Name(), path)
	}

	return wrap("replace", err)
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
