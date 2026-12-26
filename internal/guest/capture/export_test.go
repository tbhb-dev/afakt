// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture

import "context"

// HalfCloseTimeout is how long a half-closed connection waits with no bytes.
const HalfCloseTimeout = halfCloseTimeout

// Relay exposes relayWith for tests that need virtual time without TCP sockets.
func Relay(ctx context.Context, client, upstream Conn, resetClient func()) {
	relayWith(ctx, client, upstream, resetClient)
}
