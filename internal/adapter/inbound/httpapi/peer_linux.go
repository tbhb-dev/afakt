// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func peerUID(fd uintptr) (int, error) {
	peer, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read peer: %w", err)
	}

	return int(peer.Uid), nil
}
