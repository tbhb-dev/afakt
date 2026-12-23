// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"
)

const privateDir = 0o700

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// NextData returns the first offset at or after offset where file holds data, and
// [io.EOF] when there's none. It can move the file's read and write position.
func NextData(file *os.File, offset int64) (int64, error) {
	next, err := unix.Seek(int(file.Fd()), offset, unix.SEEK_DATA)

	switch {
	case err == nil:
		return next, nil
	case errors.Is(err, unix.ENXIO):
		return 0, io.EOF
	case !errors.Is(err, unix.ENOTTY) && !errors.Is(err, unix.ENOTSUP):
		return 0, fmt.Errorf("find data: %w", err)
	}

	// This file system can't tell where the holes are, so all of the file is data.
	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	if offset >= info.Size() {
		return 0, io.EOF
	}

	return offset, nil
}

// TryLock takes the lock on the file at path without waiting. It returns
// [ErrLocked] when someone else holds it.
func TryLock(path string, mode Mode) (*Lock, error) {
	lock, err := acquire(path, mode, unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return nil, ErrLocked
	}

	return lock, err
}

// WaitLock blocks until it has the lock on the file at path. It returns
// [os.ErrNotExist] if the file is gone before it can open it.
func WaitLock(path string, mode Mode) (*Lock, error) {
	return acquire(path, mode, 0)
}

func acquire(path string, mode Mode, flags int) (*Lock, error) {
	file, err := os.Open(path) //nolint:gosec // The caller chose its own folder.
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	how := unix.LOCK_EX
	if mode == Shared {
		how = unix.LOCK_SH
	}

	for {
		err = unix.Flock(int(file.Fd()), how|flags)
		if err == nil {
			return &Lock{file: file}, nil
		}

		if !errors.Is(err, unix.EINTR) {
			_ = file.Close()

			return nil, fmt.Errorf("lock: %w", err)
		}
	}
}

// Unlock releases the lock at once, including for any process that has a copy of
// it. So after [Lock.ShareWith], use [Lock.Close] to leave the child its lock.
func (l *Lock) Unlock() error {
	return errors.Join(wrap("unlock", unix.Flock(int(l.file.Fd()), unix.LOCK_UN)), l.Close())
}

// ShareWith passes the lock to command, which then holds it for as long as it
// runs. Call it before command starts.
func (l *Lock) ShareWith(command *exec.Cmd) {
	command.ExtraFiles = append(command.ExtraFiles, l.file)
}

// MakePrivate makes folder, or closes it to every other account if it exists.
func MakePrivate(folder string) error {
	//nolint:gosec // A folder needs the search bit.
	return errors.Join(os.MkdirAll(folder, privateDir), os.Chmod(folder, privateDir))
}
