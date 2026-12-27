// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sockets opens Unix sockets on Windows, which can't say who connects.
package sockets

import (
	"context"
	"errors"
	"net"
)

// Driver is the sockets driver for Windows.
type Driver struct{}

// Listen opens a Unix socket. It keeps any file that's already at path, and fails.
func (Driver) Listen(ctx context.Context, path string) (net.Listener, error) {
	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "unix", path)

	return listener, errors.Join(err)
}

// Peer fails, because this system can't say who connects.
func (Driver) Peer(uintptr) (int, error) { return 0, errors.ErrUnsupported }

// SameUser is always false, because this system can't say who connects.
func (Driver) SameUser(net.Conn) bool { return false }
