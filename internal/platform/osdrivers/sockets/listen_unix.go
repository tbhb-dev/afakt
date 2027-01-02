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
)

const (
	socketMode = 0o600
	folderMode = 0o700
	// What ErrKept says that afakt deletes.
	deletable = "yours, in a folder of yours with mode 0700"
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
	err := clearPath(ctx, path, syscall.ECONNREFUSED, func(refused fs.FileInfo) error {
		return remove(path, refused, owned)
	})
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

// remove deletes the refused socket only where no other user can have put something
// else in its place.
func remove(path string, refused fs.FileInfo, owned func(fs.FileInfo) bool) error {
	folder, folderErr := os.Lstat(filepath.Dir(path))

	current, err := os.Lstat(path)
	if err != nil || folder == nil || current == nil {
		return fmt.Errorf("inspect the socket: %w", errors.Join(folderErr, err))
	}

	private := folder.IsDir() && folder.Mode().Perm() == folderMode && owned(folder)
	if !private || !unchanged(refused, current) || !owned(current) {
		return ErrKept
	}

	return errors.Join(os.Remove(path))
}
