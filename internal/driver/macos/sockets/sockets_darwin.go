// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens Unix sockets, and reads who is at the other end, on macOS.
package sockets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/sockets"
)

// Driver is the sockets driver for macOS.
type Driver struct{}

// Listen opens a Unix socket for this user alone. It replaces one that a killed
// program left behind.
func (Driver) Listen(ctx context.Context, path string) (net.Listener, error) {
	listener, err := sockets.Listen(ctx, path, owned)

	return listener, errors.Join(err)
}

// Peer returns the user ID of the process at the other end of the Unix socket fd.
func (Driver) Peer(fd uintptr) (int, error) {
	peer, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read peer: %w", err)
	}

	return int(peer.Uid), nil
}

// SameUser reports whether this process's user is at the other end of conn.
func (d Driver) SameUser(conn net.Conn) bool { return sockets.SameUser(conn, d.Peer) }

func owned(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)

	return ok && int(stat.Uid) == os.Geteuid()
}
