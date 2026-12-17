// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/domain/port"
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
		return store, fmt.Errorf("open store: %w", err)
	}

	// The greeting inserts a fixed event ID and is only for ephemeral stores.
	if path != ":memory:" {
		return store, nil
	}

	err = roundTrip(ctx, store)
	if err != nil {
		return store, errors.Join(err, store.Close())
	}

	return store, nil
}

func roundTrip(ctx context.Context, store port.Store) error {
	err := store.WriteEvent(ctx, 1, "hello")
	if err != nil {
		return fmt.Errorf("write greeting: %w", err)
	}

	_, err = store.ReadEvent(ctx, 1)
	if err != nil {
		return fmt.Errorf("read greeting: %w", err)
	}

	return nil
}
