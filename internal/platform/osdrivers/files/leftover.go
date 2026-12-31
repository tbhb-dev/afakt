// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"net"
)

// Dial opens a Unix socket, as sockets.Dial does. The caller passes it, because package
// sockets imports this one on Windows.
type Dial func(ctx context.Context, path string) (*net.UnixConn, error)

// RemoveLeftoverSocket deletes what a killed server leaves on Windows: a Unix socket at
// path that refuses a connection. It keeps any other file, and a socket that a program
// answers on, so that the listener then refuses it. On Linux and macOS it does nothing,
// because the listener there replaces such a socket itself.
//
// Call it only while holding a lock that keeps every other server off path.
func RemoveLeftoverSocket(ctx context.Context, path string, dial Dial) error {
	return removeLeftoverSocket(ctx, path, dial)
}
