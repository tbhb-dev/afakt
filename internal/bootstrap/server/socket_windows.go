// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"net"
)

func listenSocket(ctx context.Context, path string) (net.Listener, error) {
	var lc net.ListenConfig

	return lc.Listen(ctx, unixNetwork, path) //nolint:wrapcheck // The caller adds the path.
}
