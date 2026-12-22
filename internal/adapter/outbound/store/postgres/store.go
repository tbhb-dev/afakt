// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib" // Register the database/sql driver.

	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists workloads and their messages.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
	store, err := records.Open(ctx, "pgx", path, func(*sql.DB) error {
		return migrateDatabase(ctx, path)
	})
	if err != nil {
		return Store{}, fmt.Errorf("open postgres: %w", err)
	}

	return store, nil
}

// The driver holds an advisory lock, so servers that open one database take
// turns. It gets its own pool, which closing the driver releases.
func migrateDatabase(ctx context.Context, path string) error {
	database, err := sql.Open("pgx", path)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = database.Close() }()

	const outdated = `SELECT to_regclass('events') IS NOT NULL
		AND to_regclass('schema_migrations') IS NULL`

	err = records.CheckRecorded(ctx, database, outdated)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	var config pgxmigrate.Config

	driver, err := pgxmigrate.WithInstance(database, &config)
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}
	defer func() { _ = driver.Close() }()

	return errors.Join(records.Migrate(migrations, driver))
}

// Connect opens the configured database without exposing credentials in errors.
func Connect(ctx context.Context, address, passwordFile string) (Store, error) {
	if passwordFile != "" {
		parsed, err := url.Parse(address)
		if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
			return Store{}, errConnect
		}

		data, err := os.ReadFile(passwordFile) // #nosec G304 -- Operator-provided secret path.
		if err != nil {
			return Store{}, fmt.Errorf("AFAKT_POSTGRES_PASSWORD_FILE: %w", err)
		}

		query := parsed.Query()
		query.Set("password", strings.TrimRight(string(data), "\r\n"))
		parsed.RawQuery = query.Encode()
		address = parsed.String()
	}

	// Schema errors carry no address, and the operator has to act on them.
	store, err := Open(ctx, address)
	if errors.Is(err, records.ErrOutdated) || errors.Is(err, records.ErrMigration) {
		return Store{}, err
	}

	if err != nil {
		return Store{}, errConnect
	}

	return store, nil
}

var errConnect = errors.New("cannot open PostgreSQL database")
