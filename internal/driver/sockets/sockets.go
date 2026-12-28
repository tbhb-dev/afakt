// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens Unix sockets for one user, and says who is at the other end
// of one. The package host picks the driver of the system that a program is built for.
package sockets

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// SameUser reports whether the process at the other end of conn runs as this
// process's user. It's false for a connection that isn't over a Unix socket, and for
// one whose user peer can't name.
func SameUser(conn net.Conn, peer func(fd uintptr) (int, error)) bool {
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
