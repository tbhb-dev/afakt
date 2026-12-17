// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/domain/port"
)

func openStore(ctx context.Context) (sqlite.Store, error) {
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		return store, fmt.Errorf("open store: %w", err)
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
