// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files gives local workloads the same file primitives on Linux, macOS and
// Windows: locks that pass to a child process, private files and folders, files
// that change as a whole, capped writers and the search for data in a sparse file.
package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const private = 0o600

// ErrLocked reports a lock that someone else holds.
var ErrLocked = errors.New("the file is locked")

// Mode says whether a lock admits other holders.
type Mode int

// [Shared] locks coexist. An [Exclusive] lock is alone.
const (
	Shared Mode = iota
	Exclusive
)

// Lock is a lock in hand. It ends when every process that holds it has let go.
type Lock struct{ file *os.File }

// Close closes this process's copy of the lock, for use after handing it to a
// child. A forked process keeps a copy until it runs its program, so call
// [Lock.Unlock] when the lock has to be free on return.
func (l *Lock) Close() error { return wrap("close the lock", l.file.Close()) }

// Stat describes the locked file, wherever its path leads by now.
func (l *Lock) Stat() (os.FileInfo, error) {
	info, err := l.file.Stat()

	return info, wrap("inspect the lock", err)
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

// Replace writes data to path. A reader sees the old file or the whole new one. On
// Linux and macOS, only this account can read it. On Windows, it gets the rights of
// its folder, which [MakePrivate] can close. The name of the temporary file starts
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

// Limit returns a writer that forwards at most limit bytes to to, then discards
// input while still reporting success. It caps what a guest's console output can
// take of the host's disk. It isn't safe for concurrent use.
func Limit(to io.Writer, limit int) io.Writer { return &limited{to: to, left: limit} }

type limited struct {
	to   io.Writer
	left int
}

func (l *limited) Write(data []byte) (int, error) {
	kept := min(len(data), l.left)
	l.left -= kept

	_, err := l.to.Write(data[:kept])
	if err != nil {
		return 0, wrap("write", err)
	}

	return len(data), nil
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
