// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"fmt"

	_ "modernc.org/sqlite" // Register the database/sql driver.

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists events and agent records.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
	store, err := records.Open(ctx, "sqlite", path, createEvents, createAgent)
	if err != nil {
		return Store{}, fmt.Errorf("open sqlite: %w", err)
	}

	return store, nil
}
