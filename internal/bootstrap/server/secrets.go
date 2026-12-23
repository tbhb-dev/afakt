// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	defaultDeployment = "default"
	lockCheckInterval = 15 * time.Second
)

// memoryLock is the lock of an in-memory SQLite database, which no other process shares.
type memoryLock struct{}

func (memoryLock) Held(context.Context) error { return nil }
func (memoryLock) Release() error             { return nil }

//nolint:ireturn // Returns SQLite, PostgreSQL, or in-memory lock.
func lockServer(ctx context.Context, cfg config.Config) (port.ServerLock, error) {
	if cfg.PostgresURL != "" {
		//nolint:wrapcheck // Callers wrap with server context.
		return postgres.LockServer(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile)
	}

	if cfg.Folders.Store == "" {
		return memoryLock{}, nil
	}

	if !filepath.IsAbs(cfg.Folders.Store) {
		return nil, fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
	}

	err := config.PrepareDirectory(cfg.Folders.Store)
	if err != nil {
		return nil, fmt.Errorf("create workload state: %w", err)
	}

	//nolint:wrapcheck // Callers wrap with server context.
	return sqlite.LockServer(filepath.Join(cfg.Folders.Store, "server.db"))
}

// startSecrets wires the database records and audit log into the secrets service
// and runs Recover before the server serves requests. Store failures are warned
// and do not stop the server; a lost lock or broken audit log is fatal.
func startSecrets(
	ctx context.Context,
	log *slog.Logger,
	sql postgres.Store,
	lock port.ServerLock,
	values port.SecretValueStore,
) error {
	service := secrets.New(sql, values, sql, lock, log, defaultDeployment)

	err := service.Recover(ctx)
	if errors.Is(err, port.ErrServerLockLost) || errors.Is(err, secrets.ErrAuditUnavailable) {
		return fmt.Errorf("recover secrets: %w", err)
	}

	if err != nil {
		log.WarnContext(ctx, "secret recovery incomplete", "error", err)
	}

	return nil
}

// watchLock polls lock.Held at interval, also when idle, and cancels the server
// context as soon as the lock is lost.
func watchLock(
	ctx context.Context, cancel context.CancelFunc, lock port.ServerLock,
	interval time.Duration, log *slog.Logger,
) (func(), func() error) {
	watchCtx, stopWatch := context.WithCancel(ctx)
	done := make(chan struct{})

	var lost atomic.Pointer[error]

	go func() {
		defer close(done)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				err := lock.Held(watchCtx)
				if err != nil {
					lost.Store(&err)
					log.ErrorContext(watchCtx, "server lock lost", "error", err)
					cancel()

					return
				}
			}
		}
	}()

	return func() { stopWatch(); <-done }, func() error {
		if ptr := lost.Load(); ptr != nil {
			return *ptr
		}

		return nil
	}
}
