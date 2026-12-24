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
	"syscall"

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

// Used returns the bytes that the file of info takes on its disk, which is less
// than its size when it has holes.
func Used(info os.FileInfo) int64 {
	// The blocks of a file are counted in units of 512 bytes.
	const block = 512

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}

	return stat.Blocks * block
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

// OwnedDir makes folder unless it exists, and refuses one that's a link, that
// another account owns, or that others can open. Its parent must exist.
func OwnedDir(folder string) error {
	err := os.Mkdir(folder, privateDir)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("make folder: %w", err)
	}

	return CheckOwnedDir(folder)
}

// CheckOwnedDir refuses what [OwnedDir] refuses, and a missing folder. It makes
// and changes nothing.
func CheckOwnedDir(folder string) error {
	dir, err := unix.Open(folder, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open folder %q: %w", folder, err)
	}
	defer func() { _ = unix.Close(dir) }()

	var stat unix.Stat_t

	err = unix.Fstat(dir, &stat)
	if err != nil {
		return fmt.Errorf("inspect folder %q: %w", folder, err)
	}

	if int(stat.Uid) != os.Geteuid() || os.FileMode(stat.Mode).Perm() != privateDir {
		return fmt.Errorf("%q must belong to you and have mode 0700: %w", folder, os.ErrPermission)
	}

	return nil
}

// MakePrivate makes folder, or closes it to every other account if it exists.
func MakePrivate(folder string) error {
	//nolint:gosec // A folder needs the search bit.
	return errors.Join(os.MkdirAll(folder, privateDir), os.Chmod(folder, privateDir))
}
