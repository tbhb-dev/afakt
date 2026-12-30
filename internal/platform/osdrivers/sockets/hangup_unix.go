// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// POLLOUT reports a full close as POLLHUP without consuming bytes or treating a
// half-closed writer as gone.
func hungUp(raw syscall.RawConn) bool {
	var closed bool

	err := raw.Control(func(fd uintptr) {
		//nolint:gosec // File descriptors are signed 32-bit integers on Darwin.
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT, Revents: 0}}
		ready, pollErr := unix.Poll(fds, 0)
		closed = pollErr == nil && ready > 0 &&
			fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0
	})

	return err != nil || closed
}
