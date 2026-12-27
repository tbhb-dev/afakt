// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const maxSymlinkHops = 16

// LockServer takes the lock that keeps a second server off the database file at
// path. It's the system's lock on a file beside the database, which doesn't have to
// exist.
func LockServer(path string) (*ServerLock, error) {
	beside, err := lockPath(path)
	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	err = atomicfile.Create(beside)
	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	lock, err := host.New().TryLock(beside, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil, fmt.Errorf("%w: another afakt server uses the folder %s",
			ownership.ErrServerRunning, filepath.Dir(beside))
	}

	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	return &ServerLock{lock: lock, path: beside, released: atomic.Bool{}}, nil
}

// ServerLocker takes the lock of the database file at Path, which has to be absolute.
// Prepare makes the folder of that file ready first.
type ServerLocker struct {
	Path    string
	Prepare func(context.Context) error
}

// Take also returns the path of the lock file.
//
//nolint:ireturn // Take has to match Locker, also for a file.
func (l ServerLocker) Take(ctx context.Context) (app.Lock, string, error) {
	if !filepath.IsAbs(l.Path) {
		return nil, "", fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
	}

	err := l.Prepare(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("create workload state: %w", err)
	}

	lock, err := LockServer(l.Path)
	if err != nil {
		return nil, "", err
	}

	return lock, lock.path, nil
}

// ServerLock is an [app.Lock].
type ServerLock struct {
	lock     files.Lock
	path     string
	released atomic.Bool
}

// Held only looks for a release, because the system never takes a file lock back.
func (l *ServerLock) Held(context.Context) error {
	if l.released.Load() {
		return ownership.ErrServerLockLost
	}

	return nil
}

// Release frees the lock. Releasing twice succeeds.
func (l *ServerLock) Release(context.Context) error {
	if l.released.Swap(true) {
		return nil
	}

	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release the server's lock: %w", err)
	}

	return nil
}

// lockPath resolves symbolic links in path so two names for the same SQLite
// file share one lock file.
func lockPath(path string) (string, error) {
	for range maxSymlinkHops {
		realPath, err := filepath.EvalSymlinks(path)
		if err == nil {
			return realPath + ".lock", nil
		}

		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("resolve database path: %w", err)
		}

		target, readErr := os.Readlink(path)
		if readErr != nil {
			dir, dirErr := filepath.EvalSymlinks(filepath.Dir(path))
			if dirErr != nil {
				return "", fmt.Errorf("resolve database directory: %w", dirErr)
			}

			return filepath.Join(dir, filepath.Base(path)) + ".lock", nil
		}

		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}

		path = target
	}

	return "", fmt.Errorf("resolve database path: %w", os.ErrInvalid)
}
