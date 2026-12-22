// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
)

func openStore(ctx context.Context, state string, logger *slog.Logger) (sqlite.Store, error) {
	path := ":memory:"

	if state != "" {
		if !filepath.IsAbs(state) {
			return sqlite.Store{}, fmt.Errorf("AFAKT_VM_ASSETS: %w", os.ErrInvalid)
		}

		err := config.PrivateDir(state, logger)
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
