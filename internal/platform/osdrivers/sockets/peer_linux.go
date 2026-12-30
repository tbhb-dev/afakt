// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func peer(fd uintptr) (int, error) {
	found, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read peer: %w", err)
	}

	return int(found.Uid), nil
}
