// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // Register the database/sql driver.

	sqlitemigrate "github.com/golang-migrate/migrate/v4/database/sqlite"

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

	path += separator + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

	store, err := records.Open(ctx, "sqlite", path, migrateDatabase)
	if err != nil {
		return Store{}, fmt.Errorf("open sqlite: %w", err)
	}

	return store, nil
}

// The driver borrows the store's connection, so nothing here closes it.
func migrateDatabase(database *sql.DB) error {
	var config sqlitemigrate.Config

	driver, err := sqlitemigrate.WithInstance(database, &config)
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}

	return errors.Join(records.Migrate(migrations, driver))
}
