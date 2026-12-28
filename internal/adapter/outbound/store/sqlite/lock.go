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
	"sync/atomic"

	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	folders "go.tbhb.dev/afakt/internal/driver/folders/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	databaseFile   = "server.db"
	maxSymlinkHops = 16
)

var errSharedFolder = errors.New(
	"a second server needs its own AFAKT_STORAGE_ASSETS, port, and server.socket",
)

// Folder is the server's folder at the absolute path State. A server that keeps nothing
// has an empty State.
type Folder struct {
	State string
	Log   *slog.Logger
}

// Acquire takes the lock that keeps every other server off the folder with server.db,
// link.sock, and sign-ins. A server with PostgreSQL takes it too, on the lock file of a
// server.db that it doesn't have. It's an [app.Acquire].
//
//nolint:ireturn // The lock of a file, or of nothing.
func (f Folder) Acquire(ctx context.Context) (app.Lock, string, error) {
	if f.State == "" {
		return memoryLock{}, "", nil
	}

	if !filepath.IsAbs(f.State) {
		return nil, "", fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
	}

	err := f.prepare(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("create workload state: %w", err)
	}

	lock, err := lockServer(filepath.Join(f.State, databaseFile))
	if errors.Is(err, ownership.ErrServerRunning) {
		return nil, "", fmt.Errorf("%w: %w", err, errSharedFolder)
	}

	if err != nil {
		return nil, "", err
	}

	return lock, lock.path, nil
}

// prepare makes the folder private, and warns when that changed its permissions. The
// warning names the folder by its use, because logs don't contain paths.
func (f Folder) prepare(ctx context.Context) error {
	before, _ := os.Lstat(f.State)

	err := folders.New().PrepareDirectory(f.State)
	if err != nil {
		return errors.Join(err)
	}

	after, _ := os.Lstat(f.State)
	if before != nil && after != nil && before.Mode() != after.Mode() {
		f.Log.WarnContext(ctx, "changed a folder's permissions", "folder", "database",
			"before", before.Mode().String(), "after", after.Mode().String())
	}

	return nil
}

// memoryLock is the lock of a server without a folder, which no other process shares.
type memoryLock struct{}

func (memoryLock) Held(context.Context) error { return nil }
func (memoryLock) Release() error             { return nil }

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

	lock, err := host.New().TryLock(beside, files.Exclusive)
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
	lock     files.Lock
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
