// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/fileio"
)

// lock is a flock on an open file. A child that inherits the file shares it.
type lock struct{ *os.File }

// TryLock takes the lock on the file at path without waiting. It returns
// [files.ErrLocked] when someone else holds it.
//
//nolint:ireturn // Callers must not see which system's lock they have.
func (FS) TryLock(path string, mode files.Mode) (files.Lock, error) {
	return acquire(path, mode, func(try func() error) error { return try() })
}

// WaitLock waits until it has the lock on the file at path, or until ctx ends. It
// returns [os.ErrNotExist] if the file is gone before it can open it. After that, it
// keeps the file open, so it still gets the lock when the file is removed.
//
//nolint:ireturn // As above.
func (FS) WaitLock(ctx context.Context, path string, mode files.Mode) (files.Lock, error) {
	return acquire(path, mode, func(try func() error) error { return fileio.Poll(ctx, try) })
}

//nolint:ireturn // As above.
func acquire(path string, mode files.Mode, run func(try func() error) error) (files.Lock, error) {
	file, err := os.Open(path) //nolint:gosec // The caller chose its own folder.
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	how := unix.LOCK_EX | unix.LOCK_NB
	if mode == files.Shared {
		how = unix.LOCK_SH | unix.LOCK_NB
	}

	err = run(func() error { return flock(file, how) })
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("lock: %w", err)
	}

	return &lock{file}, nil
}

func flock(file *os.File, how int) error {
	for {
		err := unix.Flock(int(file.Fd()), how)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return files.ErrLocked
		}

		if !errors.Is(err, unix.EINTR) {
			return errors.Join(err)
		}
	}
}

// Unlock releases the lock at once, including for any process that has a copy of
// it. So after ShareWith, use Close to leave the child its lock.
func (l *lock) Unlock() error { return errors.Join(flock(l.File, unix.LOCK_UN), l.Close()) }

// ShareWith passes the lock to command, which then holds it for as long as it
// runs. Call it before command starts.
func (l *lock) ShareWith(command *exec.Cmd) {
	command.ExtraFiles = append(command.ExtraFiles, l.File)
}
