// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const private = 0o600

const pollLock = 20 * time.Millisecond

// ErrLocked reports a lock that someone else holds.
var ErrLocked = errors.New("the file is locked")

// Mode says whether a lock admits other holders.
type Mode int

// [Shared] locks coexist. An [Exclusive] lock is alone.
const (
	Shared Mode = iota
	Exclusive
)

// Poll calls try until it returns something other than [ErrLocked], or until ctx
// ends. It calls try at least once. The drivers wait for a lock this way, because
// nothing can cancel a wait inside the kernel.
func Poll(ctx context.Context, try func() error) error {
	// ast-grep-ignore: fault-handling-003 -- Waits for a held lock, until the caller's context ends.
	for {
		err := try()
		if !errors.Is(err, ErrLocked) {
			return err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait: %w", ctx.Err())
		case <-time.After(pollLock):
		}
	}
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
// its folder, which the files driver can close. The name of the temporary file starts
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

// SocketOwner returns the user ID that owns the Unix socket at path, which owner
// reads from the file's description. Any other file, also a symbolic link to a
// socket, gives [os.ErrInvalid]. An unknown owner gives [errors.ErrUnsupported].
func SocketOwner(path string, owner func(os.FileInfo) (int, bool)) (int, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, wrap("inspect socket", err)
	}

	if info.Mode().Type() != os.ModeSocket {
		return 0, fmt.Errorf("%q isn't a socket: %w", path, os.ErrInvalid)
	}

	user, known := owner(info)
	if !known {
		return 0, wrap("find the owner of the socket", errors.ErrUnsupported)
	}

	return user, nil
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
