// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package atomicfile makes and replaces files so that no reader sees half of one.
package atomicfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/driver/files"
)

const private = 0o600

// Step is one of the four steps of [Writer.Replace].
type Step string

// The steps, in their order.
const (
	Write      Step = "write"
	Sync       Step = "sync"
	Rename     Step = "rename"
	SyncFolder Step = "sync folder"
)

var errFolder = errors.New("the folder wasn't synced")

// Writer replaces files. Its zero value does just that.
type Writer struct {
	// Fail, if set, runs before each step, and its error counts as that step's.
	// Only tests set it.
	Fail func(step Step, path string) error
}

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

// Replace writes data to path. A reader sees the old file or the whole new one. It
// writes a new file, syncs it, renames it to path, and syncs the folder, so that
// the data is still there after the computer loses power. After an error, nothing
// that the file allows may happen: path may then have the old data, or the new
// data that may not last. On Linux and macOS, only this account can read the file.
// On Windows, it gets the rights of its folder, which driver/files can close. The
// name of the temporary file starts with a dot and has no known ending, so launchd
// and systemd never load one that a crash left behind.
//
// Several callers can replace one file at once, also while others [Read] it. That's
// why both go through an [os.Root]: on Windows, only that way can a file be replaced
// while someone else replaces it or has it open. NTFS can do that. On a file system
// that can't, such as FAT, Go falls back to an ordinary rename.
func Replace(path string, data []byte) error {
	var writer Writer

	return writer.Replace(path, data)
}

// Record makes the new file path with data as [Replace] does, and leaves no file
// after an error. So whoever finds the file may act on it.
func (w Writer) Record(path string, data []byte) error {
	err := w.Replace(path, data)
	if errors.Is(err, errFolder) {
		err = errors.Join(err, os.Remove(path))
	}

	return err
}

// Keep syncs the folder of the new file at path, as after [Place], and removes the file
// if that fails. So whoever finds the file may act on it.
func (w Writer) Keep(path string) error {
	folder := filepath.Dir(path)

	err := w.step(SyncFolder, path, func() error { return files.SyncFolder(folder) })
	if err != nil {
		return wrap("keep", errors.Join(fmt.Errorf("%w: %w", errFolder, err), os.Remove(path)))
	}

	return nil
}

// Replace is [Replace] with the steps of this writer.
func (w Writer) Replace(path string, data []byte) error {
	folder := filepath.Dir(path)

	// CreateTemp makes a private file, except on Windows.
	file, err := os.CreateTemp(folder, ".new-*")
	if err != nil {
		return wrap("replace", err)
	}

	defer func() { _ = os.Remove(file.Name()) }() // Nothing is left after the rename.

	err = w.step(Write, path, func() error {
		_, written := file.Write(data)

		return written
	})
	if err == nil {
		err = w.step(Sync, path, file.Sync)
	}

	err = errors.Join(err, file.Close())
	if err == nil {
		err = w.step(Rename, path, func() error {
			return rename(folder, filepath.Base(file.Name()), filepath.Base(path))
		})
	}

	if err != nil {
		return wrap("replace", err)
	}

	err = w.step(SyncFolder, path, func() error { return files.SyncFolder(folder) })
	if err != nil {
		return wrap("replace", fmt.Errorf("%w: %w", errFolder, err))
	}

	return nil
}

func (w Writer) step(step Step, path string, run func() error) error {
	if w.Fail != nil {
		err := w.Fail(step, path)
		if err != nil {
			return err
		}
	}

	return run()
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
