// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
)

// connectStore opens the database in PostgreSQL, or else the server's own.
func connectStore(ctx context.Context, cfg config.Config) (postgres.Store, error) {
	if cfg.PostgresURL != "" {
		//nolint:wrapcheck // Callers wrap with server context.
		return postgres.Connect(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile)
	}

	return openStore(ctx, cfg.Folders.Store)
}

func openStore(ctx context.Context, state string) (sqlite.Store, error) {
	path := ":memory:"

	if state != "" {
		if !filepath.IsAbs(state) {
			return sqlite.Store{}, fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
		}

		err := config.PrepareDirectory(state)
		if err != nil {
			return sqlite.Store{}, fmt.Errorf("create workload state: %w", err)
		}

		path = filepath.Join(state, "server.db")
	}

	store, err := sqlite.Open(ctx, path)
	if err != nil {
		return store, fmt.Errorf("open store %s: %w", path, err)
	}

	return store, nil
}
