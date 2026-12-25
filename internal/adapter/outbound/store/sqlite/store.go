// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // Register the database/sql driver.

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists workloads and their messages.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}

	// Each transaction takes the write lock at its beginning, so that servers
	// migrate in turn. One that read first and then wrote could fail at once.
	path += separator + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"

	store, err := records.Open(ctx, "sqlite", path, func(database *sql.DB) error {
		return records.Migrate(ctx, database, migrations, records.Dialect{Lock: "", ShowFile: true})
	})
	if err != nil {
		return Store{}, fmt.Errorf("open sqlite: %w", err)
	}

	return store, nil
}
