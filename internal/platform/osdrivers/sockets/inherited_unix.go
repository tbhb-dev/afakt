// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// checkSocket fails unless an open socket is at descriptor.
func checkSocket(descriptor uintptr) error {
	_, err := unix.GetsockoptInt(int(descriptor), unix.SOL_SOCKET, unix.SO_TYPE)
	if err != nil {
		return fmt.Errorf("look for a socket: %w", err)
	}

	return nil
}
