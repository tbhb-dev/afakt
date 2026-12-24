// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// CheckPeer fails unless the process at the other end of conn runs as the user
// uid. lookup is [PeerUID], or a test's stand-in for it.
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
