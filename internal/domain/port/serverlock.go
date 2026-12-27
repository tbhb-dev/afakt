// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"
)

// Failures of a server's lock on its database or its folder.
var (
	// ErrServerRunning means that another server holds the lock. Each adapter adds
	// what that server uses.
	ErrServerRunning = errors.New("server-already-running")
	// ErrServerLockLost means that this server no longer holds the lock.
	ErrServerLockLost = errors.New("server-lock-lost: this server no longer holds its database")
)

// ServerLock is one server's sole hold on its database, which each adapter takes
// without waiting. It also ends when the server's process does.
type ServerLock interface {
	// Held asks whether the server still holds the lock. After it has answered
	// with ErrServerLockLost, it never returns nil again.
	Held(ctx context.Context) error
	// Release frees the lock. Releasing twice succeeds.
	Release() error
}
