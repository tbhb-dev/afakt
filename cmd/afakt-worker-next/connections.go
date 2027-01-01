// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	workerLockFile     = "worker.lock"
	telemetryStopLimit = 5 * time.Second
)

var errSharedWorkerFolder = errors.New(
	"a second worker needs its own --data-dir or AFAKT_NEXT_STORAGE_ASSETS",
)

type workerLock struct {
	lock     *files.Lock
	path     string
	released atomic.Bool
}

// Held only reports a local release because the OS holds the file lock until unlock or exit.
func (l *workerLock) Held(context.Context) error {
	if l.released.Load() {
		return ownership.ErrServerLockLost
	}

	return nil
}

// Release frees the lock. Releasing twice succeeds.
func (l *workerLock) Release() error {
	if l.released.Swap(true) {
		return nil
	}

	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release worker folder lock: %w", err)
	}

	return nil
}

func acquireWorkerFolder(
	ctx context.Context, dataDir string, log *slog.Logger,
) (*workerLock, string, error) {
	err := privatefolder.Prepare(ctx, log, dataDir, "worker")
	if err != nil {
		return nil, "", fmt.Errorf("prepare worker data folder: %w", err)
	}

	realDir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return nil, "", fmt.Errorf("resolve worker data folder: %w", err)
	}

	lockPath := filepath.Join(realDir, workerLockFile)

	err = atomicfile.Create(lockPath)
	if err != nil {
		return nil, "", fmt.Errorf("create worker lock file: %w", err)
	}

	lock, err := files.TryLock(lockPath, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil, "", fmt.Errorf(
			"another afakt worker uses the folder %s: %w", realDir, errSharedWorkerFolder,
		)
	}

	if err != nil {
		return nil, "", fmt.Errorf("lock worker data folder: %w", err)
	}

	return &workerLock{lock: lock, path: lockPath, released: atomic.Bool{}}, lockPath, nil
}

// connections holds the shared resources opened before modules start and closed
// after modules and health stop.
type connections struct {
	release       func()
	stopTelemetry func(time.Duration)
	record        *telemetry.HTTP // Records the listeners' requests.
}

// connect locks the data folder and starts telemetry.
func connect(
	ctx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	version string,
	lookup func(string) (string, bool),
) (connections, error) {
	acquire := func(lockCtx context.Context) (ownership.Acquired, string, error) {
		lock, path, err := acquireWorkerFolder(lockCtx, cfg.dataDir, log)

		return ownership.Acquired{Lock: lock}, path, err
	}

	_, release, err := ownership.Take(ctx, acquire, nil, false, log)
	if err != nil {
		return connections{}, fmt.Errorf("acquire data folder lock: %w", err)
	}

	providers, err := telemetry.New(ctx, programName, version, lookup)
	if err != nil {
		release()

		return connections{}, fmt.Errorf("start telemetry: %w", err)
	}

	conn := connections{release: release, stopTelemetry: nil, record: providers.HTTP()}
	if providers != nil { // Nil when nothing collects telemetry.
		conn.stopTelemetry = providers.Stop
	}

	return conn, nil
}

// close flushes telemetry, and releases the folder lock last.
func (c connections) close() {
	if c.stopTelemetry != nil {
		c.stopTelemetry(telemetryStopLimit)
	}

	if c.release != nil {
		c.release()
	}
}
