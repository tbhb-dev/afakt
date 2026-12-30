// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

const (
	unixNetwork  = "unix"
	socketMode   = 0o600
	folderMode   = 0o700
	probeTimeout = time.Second
)

// A refused connection shows that nobody has the socket open, on Linux and macOS.
func listen(ctx context.Context, path string) (net.Listener, error) {
	return listenOwned(ctx, path, owned)
}

// owned reports whether a file belongs to this process's user.
func owned(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)

	return ok && int(stat.Uid) == os.Geteuid()
}

func listenOwned(
	ctx context.Context, path string, owned func(fs.FileInfo) bool,
) (net.Listener, error) {
	err := clearPath(ctx, path, owned)
	if err != nil {
		return nil, err
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, unixNetwork, path)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = secure(listener, path)
	if err != nil {
		return nil, err
	}

	return listener, nil
}

// secure lets only this user connect, or closes the listener.
func secure(listener net.Listener, path string) error {
	err := os.Chmod(path, socketMode)
	if err != nil {
		return fmt.Errorf("secure the socket: %w", errors.Join(err, listener.Close()))
	}

	return nil
}

//nolint:forbidigo // The dial is local, and probeTimeout limits it.
func clearPath(ctx context.Context, path string, owned func(fs.FileInfo) bool) error {
	found, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("inspect the socket: %w", err)
	}

	// Linux also refuses a connection to a normal file, so check the type first.
	if found.Mode().Type() != fs.ModeSocket {
		return ErrNotSocket
	}

	dialer := net.Dialer{Timeout: probeTimeout} //nolint:exhaustruct_v5 // Defaults fit a probe.

	conn, err := dialer.DialContext(ctx, unixNetwork, path)
	if err == nil {
		_ = conn.Close()

		return ErrInUse
	}

	// Any other error, such as a timeout, doesn't show that the program is gone.
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check if a program answers: %w", err)
	}

	return remove(path, found, owned)
}

// remove deletes the refused socket only where no other user can have put something
// else in its place.
func remove(path string, refused fs.FileInfo, owned func(fs.FileInfo) bool) error {
	folder, folderErr := os.Lstat(filepath.Dir(path))

	current, err := os.Lstat(path)
	if err != nil || folder == nil || current == nil {
		return fmt.Errorf("inspect the socket: %w", errors.Join(folderErr, err))
	}

	private := folder.IsDir() && folder.Mode().Perm() == folderMode && owned(folder)
	// A new file can get the inode of a deleted one, but not its time.
	same := os.SameFile(refused, current) && refused.ModTime().Equal(current.ModTime())

	if !private || !same || !owned(current) {
		return ErrKept
	}

	return errors.Join(os.Remove(path))
}
