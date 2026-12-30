// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
)

const (
	databaseFile   = "server.db"
	maxSymlinkHops = 16
)

var errSharedFolder = errors.New(
	"a second server needs its own AFAKT_STORAGE_ASSETS, port, and server.socket",
)

// Folder is the server's folder at the absolute path State. Only a PostgreSQL server
// can run without one.
type Folder struct {
	State string
	Log   *slog.Logger
}

// Acquire takes the lock that keeps every other server off the folder with server.db,
// link.sock, and sign-ins. A server with PostgreSQL takes it too, on the lock file of a
// server.db that it doesn't have. It's an [ownership.Acquire].
func (f Folder) Acquire(ctx context.Context) (ownership.Acquired, string, error) {
	var none ownership.Acquired

	if f.State == "" {
		// With no folder, only the PostgreSQL lock can prove ownership.
		return ownership.Acquired{Lock: ownership.Unavailable{}}, "", nil
	}

	if !filepath.IsAbs(f.State) {
		return none, "", fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
	}

	err := privatefolder.Prepare(ctx, f.Log, f.State, "database")
	if err != nil {
		return none, "", fmt.Errorf("prepare the server's database folder: %w", err)
	}

	lock, err := lockServer(filepath.Join(f.State, databaseFile))
	if errors.Is(err, ownership.ErrServerRunning) {
		return none, "", fmt.Errorf("%w: %w", err, errSharedFolder)
	}

	if err != nil {
		return none, "", err
	}

	return ownership.Acquired{Lock: lock}, lock.path, nil
}

// lockServer takes the system's lock on a file beside the database at path, which
// doesn't have to exist.
func lockServer(path string) (*serverLock, error) {
	beside, err := lockPath(path)
	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	err = atomicfile.Create(beside)
	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	lock, err := files.TryLock(beside, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil, fmt.Errorf("%w: another afakt server uses the folder %s",
			ownership.ErrServerRunning, filepath.Dir(beside))
	}

	if err != nil {
		return nil, fmt.Errorf("lock server: %w", err)
	}

	return &serverLock{lock: lock, path: beside, released: atomic.Bool{}}, nil
}

type serverLock struct {
	lock     *files.Lock
	path     string
	released atomic.Bool
}

// Held only looks for a release, because the system never takes a file lock back.
func (l *serverLock) Held(context.Context) error {
	if l.released.Load() {
		return ownership.ErrServerLockLost
	}

	return nil
}

// Release frees the lock. Releasing twice succeeds.
func (l *serverLock) Release() error {
	if l.released.Swap(true) {
		return nil
	}

	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release the server's lock: %w", err)
	}

	return nil
}

// lockMigrations waits until no other process migrates the database at path, or
// until ctx ends. goose has no lock for SQLite, and two processes on a new file
// would both apply its migrations.
func lockMigrations(ctx context.Context, path string) (*files.Lock, error) {
	// The path can have settings of its own for the connection.
	file, _, _ := strings.Cut(path, "?")

	beside, err := lockPath(file)
	if err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}

	// The server holds the lock at beside for as long as it runs.
	beside = strings.TrimSuffix(beside, ".lock") + ".migrate.lock"

	err = atomicfile.Create(beside)
	if err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}

	lock, err := files.WaitLock(ctx, beside, files.Exclusive)
	if err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}

	return lock, nil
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
