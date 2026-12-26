// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"context"
	"net"
)

// ListenSocket opens a Unix socket with the access rules of its folder.
func (Resolver) ListenSocket(ctx context.Context, path string) (net.Listener, error) {
	var lc net.ListenConfig

	return lc.Listen(ctx, "unix", path) //nolint:wrapcheck // The caller adds the path.
}
