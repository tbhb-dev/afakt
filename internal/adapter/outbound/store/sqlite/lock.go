// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/files"
)

// LockServer takes the lock that keeps a second server off the database file at
// path. It's the system's lock on a file beside the database.
func LockServer(path string) (*ServerLock, error) {
	beside := path + ".lock"

	err := files.Create(beside)
	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	lock, err := files.TryLock(beside, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil, fmt.Errorf("%w (%s)", port.ErrServerRunning, beside)
	}

	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	return &ServerLock{lock: lock, released: atomic.Bool{}}, nil
}

// ServerLock is a [port.ServerLock].
type ServerLock struct {
	lock     *files.Lock
	released atomic.Bool
}

// Held only looks for a release, because the system never takes a file lock back.
func (l *ServerLock) Held(context.Context) error {
	if l.released.Load() {
		return port.ErrServerLockLost
	}

	return nil
}

// Release frees the lock. Releasing twice succeeds.
func (l *ServerLock) Release() error {
	if l.released.Swap(true) {
		return nil
	}

	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release the server's lock: %w", err)
	}

	return nil
}
