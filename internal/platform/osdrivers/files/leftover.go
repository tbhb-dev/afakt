// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import "context"

// RemoveLeftoverSocket deletes what a killed server leaves on Windows: a Unix socket at
// path that refuses a connection. It keeps any other file, and a socket that a program
// answers on, so that the listener then refuses it. On Linux and macOS it does nothing,
// because the listener there replaces such a socket itself.
//
// Call it only while holding a lock that keeps every other server off path.
func RemoveLeftoverSocket(ctx context.Context, path string) error {
	return removeLeftoverSocket(ctx, path)
}
