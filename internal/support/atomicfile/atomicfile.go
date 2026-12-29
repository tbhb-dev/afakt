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

// Create ensures that a file exists at path, such as a lock. It leaves an existing one as is.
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

	return wrap("create the file", err)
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
//
// Several callers can replace one file at once, also while others [Read] it. That's
// why both go through an [os.Root]: on Windows, only that way can a file be replaced
// while someone else replaces it or has it open. NTFS can do that. On a file system
// that can't, such as FAT, Go falls back to an ordinary rename.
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
		err = rename(filepath.Dir(path), filepath.Base(file.Name()), filepath.Base(path))
	}

	return wrap("replace", err)
}

func rename(folder, from, target string) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = root.Close() }()

	return wrap("in "+folder, root.Rename(from, target)) // Its error has only the two names.
}

// Read returns the content of a file that others may [Replace] meanwhile. On Windows,
// [os.ReadFile] would make them fail.
func Read(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, wrap("read", err)
	}

	defer func() { _ = root.Close() }()

	data, err := root.ReadFile(filepath.Base(path))

	return data, wrap("read "+path, err)
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
