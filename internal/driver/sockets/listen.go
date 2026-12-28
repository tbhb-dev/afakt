// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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

var (
	// ErrInUse reports a program that answers on the socket.
	ErrInUse = errors.New("server-already-running: a program answers on this socket")
	// ErrNotSocket reports another file, or a link, at the socket's path.
	ErrNotSocket = errors.New("the file isn't a socket, so afakt keeps it")
	// ErrKept reports a socket without a program, where another user could have put
	// something else in its place.
	ErrKept = errors.New("nothing answers on this socket, but afakt deletes only yours, " +
		"in a folder of yours with mode 0700: check that no server uses it, then delete it")
)

// Listen opens a Unix socket at path for this user alone, on a system where a refused
// connection shows that nobody has the socket open. owned reports whether a file belongs to this process's user.
//
// It deletes a file only if that's a socket that refuses a connection, and is still
// the same one afterward, with this user as the owner, in a folder of this user with
// mode 0700. The caller adds the path to an error.
func Listen(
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

//nolint:forbidigo // A probe with a limit of 1 second, for a server that still runs.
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

	// Any other error, such as a timeout, doesn't show that the server is gone.
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check for a running server: %w", err)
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
