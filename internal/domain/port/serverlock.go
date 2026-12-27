// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import "context"

// ServerLock is one server's sole hold on its database, which each adapter takes
// without waiting. It also ends when the server's process does.
type ServerLock interface {
	// Held asks whether the server still holds the lock. After it has answered
	// with ownership.ErrServerLockLost, it never returns nil again.
	Held(ctx context.Context) error
	// Release frees the lock. Releasing twice succeeds.
	Release() error
}
