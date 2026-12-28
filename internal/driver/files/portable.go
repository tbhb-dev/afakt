// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

const pollLock = 20 * time.Millisecond

// ErrLocked reports a lock that someone else holds.
var ErrLocked = errors.New("the file is locked")

// Mode says whether a lock admits other holders.
type Mode int

// [Shared] locks coexist. An [Exclusive] lock is alone.
const (
	Shared Mode = iota
	Exclusive
)

// Poll calls try until it returns something other than [ErrLocked], or until ctx
// ends. It calls try at least once. The drivers wait for a lock this way, because
// nothing can cancel a wait inside the kernel.
func Poll(ctx context.Context, try func() error) error {
	// ast-grep-ignore: fault-handling-003 -- Waits for a held lock, until the caller's context ends.
	for {
		err := try()
		if !errors.Is(err, ErrLocked) {
			return err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait: %w", ctx.Err())
		case <-time.After(pollLock):
		}
	}
}

// SocketOwner returns the user ID that owns the Unix socket at path, which owner
// reads from the file's description. Any other file, also a symbolic link to a
// socket, gives [os.ErrInvalid]. An unknown owner gives [errors.ErrUnsupported].
func SocketOwner(path string, owner func(os.FileInfo) (int, bool)) (int, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, wrap("inspect socket", err)
	}

	if info.Mode().Type() != os.ModeSocket {
		return 0, fmt.Errorf("%q isn't a socket: %w", path, os.ErrInvalid)
	}

	user, known := owner(info)
	if !known {
		return 0, wrap("find the owner of the socket", errors.ErrUnsupported)
	}

	return user, nil
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
