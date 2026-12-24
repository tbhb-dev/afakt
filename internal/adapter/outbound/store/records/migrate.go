// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
)

// ErrMigration means a migration failed, now or at an earlier open.
var ErrMigration = errors.New("migrate database")

// The errors of a database whose recorded version isn't this program's.
var (
	ErrTooOld = errors.New(
		"the database is older than this afakt: start the server of this version, which migrates it",
	)
	ErrTooNew = errors.New("the database is newer than this afakt: run the newer version of afakt")
)

// Dirty reports a failed migration and how to clear its record.
func Dirty(version int) error {
	repair := "delete the row in schema_migrations"
	if version > 1 {
		repair = fmt.Sprintf("set schema_migrations to version %d and dirty false", version-1)
	}

	const advice = "%w: Dirty database version %d: fix the cause, " +
		"check that it left nothing behind, then %s"

	return fmt.Errorf(advice, ErrMigration, version, repair)
}

// Dialect is what differs between the databases when they migrate.
type Dialect struct {
	// Lock is the statement that waits until no other server migrates. It's
	// empty for SQLite, where the transaction waits as it begins.
	Lock string
	// ShowFile adds the text of a failed file to its error.
	ShowFile bool
}

// Files lists the migrations in order. They're numbered from 1 without gaps, so
// a file's place is its version.
func Files(migrations fs.FS) ([]string, error) {
	files, err := fs.Glob(migrations, "migrations/*.up.sql")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMigration, err)
	}

	return files, nil
}

// Migrate applies the files that the database hasn't recorded. They share one
// transaction, so a server that ends partway leaves nothing behind.
func Migrate(ctx context.Context, database *sql.DB, migrations fs.FS, dialect Dialect) error {
	files, err := Files(migrations)
	if err != nil {
		return err
	}

	transaction, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}
	defer func() { _ = transaction.Rollback() }()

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

	err = apply(ctx, transaction, migrations, files, version, dialect.ShowFile)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	return nil
}

// apply runs the files that follow version and commits their record. A failed
// file leaves only its record, so that later starts don't run it again.
func apply(
	ctx context.Context,
	transaction *sql.Tx,
	migrations fs.FS,
	files []string,
	version int,
	showFile bool,
) error {
	var failed error

	for _, file := range files[version:] {
		body, err := fs.ReadFile(migrations, file)
		if err != nil {
			return fmt.Errorf("read migration: %w", err)
		}

		_, err = transaction.ExecContext(ctx, "SAVEPOINT migration")
		if err != nil {
			return fmt.Errorf("%w", err)
		}

		version++

		_, failed = transaction.ExecContext(ctx, string(body))
		if failed == nil {
			continue
		}

		if showFile {
			failed = fmt.Errorf("%w in line 0: %s", failed, body)
		}

		// Some errors end the whole transaction in SQLite. Without the savepoint,
		// a record would then be on its own, outside of any transaction.
		_, err = transaction.ExecContext(ctx, "ROLLBACK TO SAVEPOINT migration")
		if err != nil {
			return errors.Join(failed, err)
		}

		break
	}

	// TRUNCATE fails where PostgreSQL preloads Apache AGE without the extension.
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

// Querier is a database or one of its transactions.
type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Compare returns the recorded version, with an error unless it's latest. A
// table without a record counts as version zero.
func Compare(ctx context.Context, database Querier, latest int) (int, error) {
	var (
		version int
		dirty   bool
	)

	const query = "SELECT version, dirty FROM schema_migrations"

	err := database.QueryRowContext(ctx, query).Scan(&version, &dirty)

	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		err = fmt.Errorf("read migration record: %w", err)
	case dirty:
		err = fmt.Errorf("%w", Dirty(version))
	case version < latest:
		err = fmt.Errorf("%w (database %d, afakt %d)", ErrTooOld, version, latest)
	case version > latest:
		err = fmt.Errorf("%w (database %d, afakt %d)", ErrTooNew, version, latest)
	default:
		err = nil
	}

	return version, err
}
