// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
)

func openStore(ctx context.Context) (sqlite.Store, error) {
	path := ":memory:"

	if assets := os.Getenv("AFAKT_VM_ASSETS"); assets != "" {
		if !filepath.IsAbs(assets) {
			return sqlite.Store{}, fmt.Errorf("AFAKT_VM_ASSETS: %w", os.ErrInvalid)
		}

		const dirMode = 0o700

		state := filepath.Join(assets, "run")

		//nolint:gosec // Absolute path selected by the operator.
		err := os.MkdirAll(state, dirMode)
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
