// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// ErrMigration means a migration failed, now or at an earlier open.
var ErrMigration = errors.New("migrate database")

// CheckRecorded returns ErrOutdated when query reports the old series' tables
// without a migration record. Call it before a driver creates the record.
func CheckRecorded(ctx context.Context, db *sql.DB, query string) error {
	var outdated bool

	err := db.QueryRowContext(ctx, query).Scan(&outdated)
	if err != nil {
		return fmt.Errorf("check migration record: %w", err)
	}

	if outdated {
		return ErrOutdated
	}

	return nil
}

// Migrate applies the files that the database hasn't recorded. A failed one
// stays recorded, and every later call reports it without changing the schema.
func Migrate(files fs.FS, driver database.Driver) error {
	source, err := iofs.New(files, "migrations")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	runner, err := migrate.NewWithInstance("iofs", source, "database", driver)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	err = runner.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	return nil
}
