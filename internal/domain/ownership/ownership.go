// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package ownership says which server has a folder and a database.
package ownership

import "errors"

// Failures of a server's lock on its database or its folder.
var (
	// ErrServerRunning means that another server holds the lock. Each adapter adds
	// what that server uses.
	ErrServerRunning = errors.New("server-already-running")
	// ErrPooled means that the address for the lock on the database reaches a pooler.
	ErrPooled = errors.New("the server's lock needs a connection to PostgreSQL without a pooler")
	// ErrServerLockLost means that this server no longer holds the lock.
	ErrServerLockLost = errors.New("server-lock-lost: this server no longer holds its database")
)

// ServerStatus is what a running server says about itself.
type ServerStatus struct {
	Version string
	// PID is the number of the server's process. Requests counts the API
	// requests and model requests that it's working on.
	PID, Requests int
}
