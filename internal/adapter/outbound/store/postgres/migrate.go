// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// migrationFiles lists the migrations in order. They're numbered from 1 without
// gaps, so a file's place is its version.
func migrationFiles() ([]string, error) {
	files, err := fs.Glob(migrations, "migrations/*.up.sql")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", records.ErrMigration, err)
	}

	return files, nil
}

// migrate applies the files that the database hasn't recorded.
//
// The migration tool's Postgres driver holds a session lock, which PgBouncer in
// transaction mode can release on another connection, and it empties its table
// with TRUNCATE, which fails where Apache AGE is preloaded without the
// extension. One transaction keeps one connection, its lock ends with it, and a
// stopped run leaves nothing behind.
func migrate(ctx context.Context, database *sql.DB, files []string) error {
	transaction, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", records.ErrMigration, err)
	}
	defer func() { _ = transaction.Rollback() }()

	// Each schema takes its own turns.
	const lock = `SELECT pg_advisory_xact_lock(
		hashtextextended('afakt.migrate.' || current_schema(), 0))`

	const create = `CREATE TABLE IF NOT EXISTS schema_migrations
		(version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)`

	for _, statement := range []string{lock, create} {
		_, err = transaction.ExecContext(ctx, statement)
		if err != nil {
			return fmt.Errorf("%w: %w", records.ErrMigration, err)
		}
	}

	// Only a database that's too old has files to apply.
	version, err := compare(ctx, transaction, len(files))
	if !errors.Is(err, records.ErrTooOld) {
		return err
	}

	err = apply(ctx, transaction, version, files[version:])
	if err != nil {
		return fmt.Errorf("%w: %w", records.ErrMigration, err)
	}

	return nil
}

// apply runs the files that follow version and commits their record. A failed
// file leaves only its record, so that later starts don't run it again.
func apply(ctx context.Context, transaction *sql.Tx, version int, files []string) error {
	var failed error

	for _, file := range files {
		body, err := migrations.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read migration: %w", err)
		}

		_, err = transaction.ExecContext(ctx, "SAVEPOINT migration")
		if err != nil {
			return fmt.Errorf("%w", err)
		}

		version++

		_, failed = transaction.ExecContext(ctx, string(body))
		if failed != nil {
			_, err = transaction.ExecContext(ctx, "ROLLBACK TO SAVEPOINT migration")
			failed = errors.Join(failed, err)

			break
		}
	}

	// DELETE stands where the tool used TRUNCATE.
	_, err := transaction.ExecContext(ctx, "DELETE FROM schema_migrations")
	if err == nil {
		const insert = "INSERT INTO schema_migrations (version, dirty) VALUES ($1, $2)"

		_, err = transaction.ExecContext(ctx, insert, version, failed != nil)
	}

	if err == nil {
		err = transaction.Commit()
	}

	return errors.Join(failed, err)
}
