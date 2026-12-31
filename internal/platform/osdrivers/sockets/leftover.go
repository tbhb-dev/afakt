// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"syscall"
	"time"
)

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

const (
	unixNetwork  = "unix"
	probeTimeout = time.Second
)

// clearPath makes room for a new socket at path. It gives remove the socket that answers a
// connection with refused, as one does that a killed program left behind. It does nothing if
// nothing is at path, and fails for anything else.
//
//nolint:forbidigo // The dial is local, and probeTimeout limits it.
func clearPath(
	ctx context.Context, path string, refused syscall.Errno, remove func(fs.FileInfo) error,
) error {
	found, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("inspect the socket: %w", err)
	}

	// The system also refuses a connection to a normal file, so check the type first.
	if found.Mode().Type() != fs.ModeSocket {
		return ErrNotSocket
	}

	dialer := net.Dialer{Timeout: probeTimeout} //nolint:exhaustruct_v5 // Defaults fit a probe.

	conn, err := dialer.DialContext(ctx, unixNetwork, path)
	if err == nil {
		_ = conn.Close()

		return ErrInUse
	}

	// Any other error, such as a timeout, doesn't show that the program is gone.
	if !errors.Is(err, refused) {
		return fmt.Errorf("check if a program answers: %w", err)
	}

	return remove(found)
}

// unchanged says if current is still the file that refused.
func unchanged(refused, current fs.FileInfo) bool {
	// A new file can get the inode of a deleted one, but not its time.
	return os.SameFile(refused, current) && refused.ModTime().Equal(current.ModTime())
}
