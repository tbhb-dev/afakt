// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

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

// SocketOwner returns the user ID that owns the Unix socket at path. Any other
// file, also a symbolic link to a socket, gives [os.ErrInvalid].
func SocketOwner(path string) (int, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, fmt.Errorf("inspect socket: %w", err)
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || info.Mode().Type() != os.ModeSocket {
		return 0, fmt.Errorf("%q isn't a socket: %w", path, os.ErrInvalid)
	}

	return int(stat.Uid), nil
}
