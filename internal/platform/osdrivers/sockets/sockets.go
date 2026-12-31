// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens Unix sockets for one user, and says who is at the other end
// of one, on the system that a program is built for.
package sockets

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// Reasons not to listen at a path. The caller adds the path, and what to do about it.
var (
	// ErrInUse reports a program that answers on the socket.
	ErrInUse = errors.New("a program answers on this socket")
	// ErrNotSocket reports another file, or a link, at the socket's path.
	ErrNotSocket = errors.New("the file isn't a socket, so afakt keeps it")
	// ErrKept reports a socket without a program, where another user could have put
	// something else in its place.
	ErrKept = errors.New("nothing answers on this socket, but afakt deletes only yours, " +
		"in a folder of yours with mode 0700")
)

// Listen opens a Unix socket at path for this user alone.
//
// On Linux and macOS, it replaces a socket that a killed program left behind. It
// deletes a file only if that's a socket that refuses a connection, and is still the
// same one afterward, with this user as the owner, in a folder of this user with mode
// 0700. On Windows, it keeps any file that's already at path, and fails.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	return listen(ctx, path)
}

// Dial opens a local Unix socket within the caller's context.
func Dial(ctx context.Context, path string) (*net.UnixConn, error) {
	//nolint:forbidigo // Local sockets use the caller's deadline and fault policy.
	var dialer net.Dialer

	conn, err := dialer.DialUnix(ctx, "unix", nil, &net.UnixAddr{Net: "unix", Name: path})

	return conn, errors.Join(err)
}

// Peer returns the user ID of the process at the other end of the Unix socket fd. It
// always fails on Windows, which can't say who connects.
func Peer(fd uintptr) (int, error) { return peer(fd) }

// SameUser reports whether the process at the other end of conn runs as this
// process's user. It's false for a connection that isn't over a Unix socket, and for
// one whose user the system can't name, as on Windows.
func SameUser(conn net.Conn) bool {
	socket, ok := conn.(*net.UnixConn)

	return ok && CheckPeer(socket, os.Geteuid(), peer) == nil
}

// CheckPeer fails unless the process at the other end of conn runs as the user uid.
// lookup finds the user of the open socket fd.
func CheckPeer(conn syscall.Conn, uid int, lookup func(fd uintptr) (int, error)) error {
	peer, unknown := 0, error(nil)

	raw, err := conn.SyscallConn()
	if err == nil {
		err = raw.Control(func(fd uintptr) { peer, unknown = lookup(fd) })
	}

	err = errors.Join(err, unknown)

	switch {
	case err != nil:
		return fmt.Errorf("find the user at the other end: %w", err)
	case peer != uid:
		return fmt.Errorf("user %d is at the other end: %w", peer, os.ErrPermission)
	}

	return nil
}
