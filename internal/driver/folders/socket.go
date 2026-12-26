// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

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

const socketMode, probeTimeout = 0o600, time.Second

var (
	errSocketInUse = errors.New("server-already-running: a program answers on this socket")
	errNotSocket   = errors.New("the file isn't a socket, so afakt keeps it")
	errKeptSocket  = errors.New("nothing answers on this socket, but afakt deletes only yours, " +
		"in a folder of yours with mode 0700: check that no server uses it, then delete it")
)

// ListenSocket opens a Unix socket for this user alone, in place of one that a
// killed server left behind. owned says that a file belongs to the current user.
// Linux and macOS share it.
func ListenSocket(
	ctx context.Context, path string, owned func(os.FileInfo) bool,
) (net.Listener, error) {
	err := clearSocket(ctx, path, owned)
	if err != nil {
		return nil, err
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "unix", path)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller adds the path.
	}

	err = os.Chmod(path, socketMode)
	if err != nil {
		return nil, fmt.Errorf("secure the socket: %w", errors.Join(err, listener.Close()))
	}

	return listener, nil
}

//nolint:forbidigo // A probe with a limit of 1 second, for a server that still runs.
func clearSocket(ctx context.Context, path string, owned func(os.FileInfo) bool) error {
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

	conn, err := dialer.DialContext(ctx, "unix", path)
	if err == nil {
		_ = conn.Close()

		return errSocketInUse
	}

	// Any other error, such as a timeout, doesn't show that the server is gone.
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check for a running server: %w", err)
	}

	return removeSocket(path, found, owned)
}

// removeSocket deletes the refused socket only where no other user can have put
// something else in its place.
func removeSocket(path string, refused fs.FileInfo, owned func(os.FileInfo) bool) error {
	folder, folderErr := os.Lstat(filepath.Dir(path))

	current, err := os.Lstat(path)
	if err != nil || folder == nil || current == nil {
		return fmt.Errorf("inspect the socket: %w", errors.Join(folderErr, err))
	}

	private := folder.IsDir() && folder.Mode().Perm() == PrivateMode && owned(folder)
	// A new file can get the inode of a deleted one, but not its time.
	same := os.SameFile(refused, current) && refused.ModTime().Equal(current.ModTime())

	if !private || !same || !owned(current) {
		return errKeptSocket
	}

	return os.Remove(path) //nolint:wrapcheck // The error has the path.
}
