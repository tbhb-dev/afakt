// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"
)

// The lock is a flock on an open file. A child that inherits the file shares it.
func tryLock(path string, mode Mode) (*Lock, error) {
	return acquire(path, mode, func(try func() error) error { return try() })
}

// waitLock keeps the file open, so it still gets the lock when the file is removed.
func waitLock(ctx context.Context, path string, mode Mode) (*Lock, error) {
	return acquire(path, mode, func(try func() error) error { return Poll(ctx, try) })
}

func acquire(path string, mode Mode, run func(try func() error) error) (*Lock, error) {
	file, err := os.Open(path) //nolint:gosec // The caller chose its own folder.
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	how := unix.LOCK_EX | unix.LOCK_NB
	if mode == Shared {
		how = unix.LOCK_SH | unix.LOCK_NB
	}

	err = run(func() error { return flock(file, how) })
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("lock: %w", err)
	}

	return &Lock{file}, nil
}

func flock(file *os.File, how int) error {
	err := unix.Flock(int(file.Fd()), how)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrLocked
	}

	return errors.Join(err)
}

// Unlock releases the lock at once, including for any process that has a copy of
// it. So after ShareWith, use Close to leave the child its lock.
func (l *Lock) Unlock() error { return errors.Join(flock(l.file, unix.LOCK_UN), l.Close()) }

// Replace gives the file of an [Exclusive] lock the content data.
func (l *Lock) Replace(data []byte) error {
	const private = 0o600 // Unused: the file is there, and keeps its mode.

	return errors.Join(os.WriteFile(l.file.Name(), data, private))
}

// ShareWith passes the lock to command, which then holds it for as long as it
// runs. Call it before command starts.
func (l *Lock) ShareWith(command *exec.Cmd) {
	command.ExtraFiles = append(command.ExtraFiles, l.file)
}
