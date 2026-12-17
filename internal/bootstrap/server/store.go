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

func checkStore(ctx context.Context) error {
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}

	return errors.Join(roundTrip(ctx, store), store.Close())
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
