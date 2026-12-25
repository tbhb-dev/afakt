// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path"
)

// ErrMigration means a migration failed. It left nothing behind.
var ErrMigration = errors.New("migrate database")

// The errors of a database whose recorded version isn't this program's.
var (
	ErrTooOld = errors.New(
		"the database is older than this afakt: start the server of this version, which migrates it",
	)
	ErrTooNew = errors.New("the database is newer than this afakt: run the newer version of afakt")
)

// Dialect is what differs between the databases when they migrate.
type Dialect struct {
	// Lock is the statement that waits until no other server migrates. It's
	// empty for SQLite, where the transaction waits as it begins.
	Lock string
}

// Files lists the migrations in order. They're numbered from 1 without gaps, so
// a file's place is its version.
func Files(migrations fs.FS) []string {
	files, _ := fs.Glob(migrations, "migrations/*.up.sql") // Only a bad pattern fails.

	return files
}

// Migrate applies the files that the database hasn't recorded. They share one
// transaction, so a server that ends partway leaves nothing behind.
func Migrate(ctx context.Context, database *sql.DB, migrations fs.FS, dialect Dialect) error {
	files := Files(migrations)

	transaction, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}
	defer func() { _ = transaction.Rollback() }()

	// The column dirty is always false. It stays because databases in use have it.
	const create = `CREATE TABLE IF NOT EXISTS schema_migrations
		(version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)`

	for _, statement := range []string{dialect.Lock, create} {
		_, err = transaction.ExecContext(ctx, statement)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMigration, err)
		}
	}

	// Only a database that's too old has files to apply.
	version, err := Compare(ctx, transaction, len(files))
	if !errors.Is(err, ErrTooOld) {
		return err
	}

	err = apply(ctx, transaction, migrations, files, version)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	return nil
}

// apply runs the files that follow version, then records the last one. Any error
// leaves the transaction uncommitted, so that the next start tries again.
func apply(
	ctx context.Context,
	transaction *sql.Tx,
	migrations fs.FS,
	files []string,
	version int,
) error {
	for index, file := range files {
		if index < version {
			continue
		}

		body, err := fs.ReadFile(migrations, file)
		if err != nil {
			return fmt.Errorf("read migration: %w", err)
		}

		_, err = transaction.ExecContext(ctx, string(body))
		if err != nil {
			return fmt.Errorf("%s: %w", path.Base(file), err)
		}
	}

	// TRUNCATE fails where PostgreSQL preloads Apache AGE without the extension.
	_, err := transaction.ExecContext(ctx, "DELETE FROM schema_migrations")
	if err == nil {
		const insert = "INSERT INTO schema_migrations (version, dirty) VALUES ($1, false)"

		_, err = transaction.ExecContext(ctx, insert, len(files))
	}

	if err == nil {
		err = transaction.Commit()
	}

	if err != nil {
		return fmt.Errorf("write migration record: %w", err)
	}

	return nil
}

// Querier is a database or one of its transactions.
type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Compare returns the recorded version, with an error unless it's latest. A
// table without a record counts as version zero.
func Compare(ctx context.Context, database Querier, latest int) (int, error) {
	var version int

	// An older afakt could record a failed file, which it had undone, as dirty.
	const query = "SELECT version - CASE WHEN dirty THEN 1 ELSE 0 END FROM schema_migrations"

	err := database.QueryRowContext(ctx, query).Scan(&version)

	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		err = fmt.Errorf("read migration record: %w", err)
	case version < latest:
		err = fmt.Errorf("%w (database %d, afakt %d)", ErrTooOld, version, latest)
	case version > latest:
		err = fmt.Errorf("%w (database %d, afakt %d)", ErrTooNew, version, latest)
	default:
		err = nil
	}

	return version, err
}
