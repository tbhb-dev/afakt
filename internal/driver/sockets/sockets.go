// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens Unix sockets for one user, and says who is at the other end
// of one. The package host picks the driver of the system that a program is built for.
package sockets

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// Driver is what each system's driver offers.
type Driver interface {
	// Listen opens a Unix socket at path for this user alone. On macOS and Linux, it
	// takes the place of one that a killed program left behind, as [Listen] says. On
	// Windows, any file at path is an error.
	Listen(ctx context.Context, path string) (net.Listener, error)
	// Peer returns the user ID of the process at the other end of the Unix socket fd.
	// Windows returns [errors.ErrUnsupported].
	Peer(fd uintptr) (int, error)
	// SameUser reports whether the process at the other end of conn runs as this
	// process's user. It's false for a connection that isn't over a Unix socket, and
	// for one whose user the system can't name.
	SameUser(conn net.Conn) bool
}

// SameUser is [Driver.SameUser], with the driver's Peer.
func SameUser(conn net.Conn, peer func(fd uintptr) (int, error)) bool {
	socket, ok := conn.(*net.UnixConn)

	return ok && CheckPeer(socket, os.Geteuid(), peer) == nil
}

// CheckPeer fails unless the process at the other end of conn runs as the user uid.
// lookup finds the user of the open socket fd, as [Driver.Peer] does.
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
