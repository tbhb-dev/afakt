// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// PeerUID returns the user ID of the process at the other end of the Unix socket fd.
func PeerUID(fd uintptr) (int, error) {
	peer, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read peer: %w", err)
	}

	return int(peer.Uid), nil
}
