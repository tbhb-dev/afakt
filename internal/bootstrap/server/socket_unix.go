// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package server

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
	socketMode   = 0o600
	folderMode   = 0o700
	probeTimeout = time.Second
)

var (
	errSocketInUse = errors.New("server-already-running: a program answers on this socket")
	errNotSocket   = errors.New("the file isn't a socket, so afakt keeps it")
	errKeptSocket  = errors.New("nothing answers on this socket, but afakt deletes a leftover " +
		"only when it's yours and in a folder with mode 0700 that's yours too: " +
		"check that no server uses it, then delete it")
)

// listenSocket opens a Unix socket for this user alone, in place of one that a
// killed server left behind.
func listenSocket(ctx context.Context, path string) (net.Listener, error) {
	err := clearSocket(ctx, path)
	if err != nil {
		return nil, err
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, unixNetwork, path)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller adds the path.
	}

	err = os.Chmod(path, socketMode)
	if err != nil {
		_ = listener.Close()

		return nil, fmt.Errorf("secure the socket: %w", err)
	}

	return listener, nil
}

func clearSocket(ctx context.Context, path string) error {
	found, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("inspect the socket: %w", err)
	}

	// Linux also refuses a connection to a normal file, so check the type first.
	if found.Mode().Type() != fs.ModeSocket {
		return errNotSocket
	}

	dialer := net.Dialer{Timeout: probeTimeout} //nolint:exhaustruct_v5 // Defaults fit a probe.

	conn, err := dialer.DialContext(ctx, unixNetwork, path)
	if err == nil {
		_ = conn.Close()

		return errSocketInUse
	}

	// Any other error, such as a timeout, doesn't show that the server is gone.
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check for a running server: %w", err)
	}

	return removeSocket(path, found)
}

// removeSocket deletes the refused socket only where no other user can have put
// something else in its place.
func removeSocket(path string, refused fs.FileInfo) error {
	folder, err := os.Lstat(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("inspect the socket's folder: %w", err)
	}

	current, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect the socket: %w", err)
	}

	private := folder.IsDir() && folder.Mode().Perm() == folderMode && owned(folder)
	// A new file can get the inode of a deleted one, but not its time.
	same := os.SameFile(refused, current) && refused.ModTime().Equal(current.ModTime())

	if !private || !same || !owned(current) {
		return errKeptSocket
	}

	err = os.Remove(path)
	if err != nil {
		return fmt.Errorf("remove the leftover socket: %w", err)
	}

	return nil
}

func owned(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)

	return ok && int(stat.Uid) == os.Geteuid()
}
