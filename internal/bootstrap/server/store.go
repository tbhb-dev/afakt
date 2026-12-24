// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
)

const databaseFile = "server.db"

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

		path = filepath.Join(state, databaseFile)
	}

	store, err := sqlite.Open(ctx, path)
	if err != nil {
		return store, fmt.Errorf("open store %s: %w", path, err)
	}

	return store, nil
}
