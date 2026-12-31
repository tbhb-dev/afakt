// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens Unix sockets for one user, and says who is at the other end
// of one, on the system that a program is built for.
package sockets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
	ErrKept = errors.New("nothing answers on this socket, but afakt deletes only " + deletable)
)

// Listen opens a Unix socket at path for this user alone.
//
// It replaces a socket that a killed program left behind. It deletes a file only if that's
// a socket that refuses a connection, and is still the same one afterward, in a folder that
// other users can't change. On Linux and macOS, that's a folder of this user with mode
// 0700, and the socket is this user's too. On Windows, it's a folder that passes CheckFolder.
//
// On Windows, the new socket has the access rules of its folder. A caller that relies on
// them calls CheckFolder first.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	return listen(ctx, path)
}

// CheckFolder fails unless the folder of a socket keeps other programs from it, on a system
// where only the folder does that. That's Windows, where the folder needs the access list
// that folders.PrepareDirectory gives a new one. Linux and macOS guard the socket itself
// with its mode, and say who connects, so there it never fails.
func CheckFolder(path string) error { return checkFolder(path) }

// CheckOwner fails unless path is a Unix socket that only this user could have put there,
// so that a client can trust who listens. Any other file, also a link to a socket, gives
// [ErrNotSocket], and a socket that another user could have made gives [os.ErrPermission].
// On Linux and macOS, the socket has to belong to this user. Windows doesn't say who owns
// it, so there its folder has to pass CheckFolder.
func CheckOwner(path string) error {
	found, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect the socket: %w", err)
	}

	if found.Mode().Type() != fs.ModeSocket {
		return ErrNotSocket
	}

	return checkOwner(path, found)
}

// Dial opens a local Unix socket within the caller's context.
func Dial(ctx context.Context, path string) (*net.UnixConn, error) {
	//nolint:forbidigo // Local sockets use the caller's deadline and fault policy.
	var dialer net.Dialer

	conn, err := dialer.DialUnix(ctx, "unix", nil, &net.UnixAddr{Net: "unix", Name: path})

	return conn, errors.Join(err)
}

// Self names the user that this process runs as, the way a record names an actor, in at
// most 32 characters: "uid:501" on Linux and macOS, and "user:" with the account's name on
// Windows. That's also the user at the other end of a connection that SameUser accepts.
func Self() (string, error) { return self() }

// SameUser reports whether the process at the other end of conn counts as this process's
// user, as CheckPeer does. It's false for a connection that isn't over a Unix socket.
func SameUser(conn net.Conn) bool {
	socket, ok := conn.(*net.UnixConn)

	return ok && CheckPeer(socket) == nil
}

// CheckPeer fails unless the process at the other end of conn, a connection over a Unix
// socket, counts as this process's user. Linux and macOS ask the system for that process's
// user. Windows has no such answer, and accepts every open connection.
func CheckPeer(conn syscall.Conn) error { return checkPeer(conn) }

// control calls check with the open socket of conn, and fails on a connection without one.
func control(conn syscall.Conn, check func(fd uintptr) error) error {
	var failed error

	raw, err := conn.SyscallConn()
	if err == nil {
		err = raw.Control(func(fd uintptr) { failed = check(fd) })
	}

	err = errors.Join(err, failed)
	if err != nil {
		return fmt.Errorf("check the user at the other end: %w", err)
	}

	return nil
}
