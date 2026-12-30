// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package database

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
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

// own has this package's set, which every database gets.
//
//go:embed migrate
var own embed.FS

var fileName = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.up\.sql$`)

type migration struct {
	version int
	files   fs.FS
	name    string // The path in files.
}

// Migrations are the files for one database, in the order of their versions.
type Migrations []migration

// Latest is the version of a database that has all of them.
func (m Migrations) Latest() int {
	if len(m) == 0 {
		return 0
	}

	return m[len(m)-1].version
}

// Collect lists the files for one of the two databases, from this package's own
// set and from one set for each module that has tables. A set has the folders
// sqlite and postgresql, with files named NNNN_name.up.sql. A file's version is
// the number in its name, so a program can leave sets out, but no two files can
// have one number.
func Collect(postgres bool, sets ...fs.FS) (Migrations, error) {
	folder := "sqlite"
	if postgres {
		folder = "postgresql"
	}

	mine, err := fs.Sub(own, "migrate")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMigration, err)
	}

	var all Migrations

	for _, set := range append([]fs.FS{mine}, sets...) {
		entries, err := fs.ReadDir(set, folder)
		if err != nil {
			return nil, fmt.Errorf("%w: a set has no files: %w", ErrMigration, err)
		}

		for _, entry := range entries {
			parts := fileName.FindStringSubmatch(entry.Name())
			if parts == nil || parts[1] == "0000" {
				return nil, fmt.Errorf("%w: %s isn't NNNN_name.up.sql, from 0001 on",
					ErrMigration, entry.Name())
			}

			version, _ := strconv.Atoi(parts[1]) // Four digits always convert.
			all = append(all, migration{version, set, path.Join(folder, entry.Name())})
		}
	}

	slices.SortStableFunc(all, func(a, b migration) int {
		return cmp.Compare(a.version, b.version)
	})

	for index := 1; index < len(all); index++ {
		if first, second := all[index-1], all[index]; first.version == second.version {
			return nil, fmt.Errorf("%w: %s and %s have one number",
				ErrMigration, path.Base(first.name), path.Base(second.name))
		}
	}

	return all, nil
}

// Migrate applies the files that follow the database's recorded version. They
// share one transaction, so a server that ends partway leaves nothing behind.
// lock is the statement that waits until no other server migrates. It's empty
// for SQLite, where the transaction waits as it begins.
func Migrate(ctx context.Context, pool *sql.DB, migrations Migrations, lock string) error {
	// No migration has failed yet, and the error can have the database's address.
	transaction, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	// The column dirty is always false.
	const create = `CREATE TABLE IF NOT EXISTS schema_migrations
		(version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)`

	for _, statement := range []string{lock, create} {
		_, err = transaction.ExecContext(ctx, statement)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMigration, err)
		}
	}

	// Only a database that's too old has files to apply.
	version, err := Compare(ctx, transaction, migrations.Latest())
	if !errors.Is(err, ErrTooOld) {
		return err
	}

	err = apply(ctx, transaction, migrations, version)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	return nil
}

// apply runs the files that follow version, then records the last one. Any error
// leaves the transaction uncommitted, so that the next start tries again.
func apply(ctx context.Context, transaction *sql.Tx, migrations Migrations, version int) error {
	for _, file := range migrations {
		if file.version <= version {
			continue
		}

		body, err := fs.ReadFile(file.files, file.name)
		if err != nil {
			return fmt.Errorf("read migration: %w", err)
		}

		_, err = transaction.ExecContext(ctx, string(body))
		if err != nil {
			return fmt.Errorf("%s: %w", path.Base(file.name), err)
		}
	}

	// SQLite has no TRUNCATE statement.
	_, err := transaction.ExecContext(ctx, "DELETE FROM schema_migrations")
	if err == nil {
		const insert = "INSERT INTO schema_migrations (version, dirty) VALUES ($1, false)"

		_, err = transaction.ExecContext(ctx, insert, migrations.Latest())
	}

	if err == nil {
		err = transaction.Commit()
	}

	if err != nil {
		return fmt.Errorf("write migration record: %w", err)
	}

	return nil
}

// Compare returns the recorded version, with an error unless it's latest. A
// table without a record counts as version zero.
func Compare(ctx context.Context, database Querier, latest int) (int, error) {
	var version int

	const query = "SELECT version FROM schema_migrations"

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
