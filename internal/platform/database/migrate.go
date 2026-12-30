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
	"time"

	"github.com/pressly/goose/v3"
)

var (
	_ error = (*fs.PathError)(nil)
	_ error = (*goose.PartialError)(nil)
)

// ErrMigration means a migration failed. The file that failed left nothing
// behind, and the files before it stay applied.
var ErrMigration = errors.New("migrate database")

// The errors of a database whose migrations aren't this program's.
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

// A file's name has its time in UTC, which is the version that goose records.
var fileName = regexp.MustCompile(`^([0-9]{14})_[a-z0-9_]+\.sql$`)

const timeInName = "20060102150405"

type migration struct {
	version int64
	files   fs.FS
	name    string // The path in files.
	entry   fs.DirEntry
}

// Migrations are the files for one of the two databases, in one flat folder, as
// goose reads them. [Collect] makes them.
type Migrations struct {
	postgres bool
	files    []migration // In the order of their times, so of their names.
}

var _ fs.ReadDirFS = Migrations{postgres: false, files: nil}

// Open implements [fs.FS].
func (m Migrations) Open(name string) (fs.File, error) {
	for _, file := range m.files {
		if path.Base(file.name) != name {
			continue
		}

		opened, err := file.files.Open(file.name)
		if err != nil {
			return nil, fmt.Errorf("read migration: %w", err)
		}

		return opened, nil
	}

	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// ReadDir implements [fs.ReadDirFS]. The only folder is ".".
func (m Migrations) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}

	entries := make([]fs.DirEntry, 0, len(m.files))
	for _, file := range m.files {
		entries = append(entries, file.entry)
	}

	return entries, nil
}

func (m Migrations) has(version int64) bool {
	return slices.ContainsFunc(m.files, func(file migration) bool {
		return file.version == version
	})
}

// Collect lists the files for one of the two databases, from this package's own
// set and from one set for each module that has tables. A set has the folders
// sqlite and postgresql, with files named YYYYMMDDHHMMSS_name.sql, the time in
// UTC, the same name in both folders. A file starts with "-- +goose Up", and has
// "-- +goose StatementBegin" and "-- +goose StatementEnd" around a trigger. Gaps
// between times are normal, but no two files can have one time.
//
// A start applies each file that the database has no row for, also one that's
// earlier than a file that it has applied already. So within one module, a new
// file has to be later than the newest one of that module on main, because their
// order matters there. Between modules it doesn't, since no foreign key crosses.
func Collect(postgres bool, sets ...fs.FS) (Migrations, error) {
	folder := "sqlite"
	if postgres {
		folder = "postgresql"
	}

	mine, err := fs.Sub(own, "migrate")
	if err != nil {
		return Migrations{}, fmt.Errorf("%w: %w", ErrMigration, err)
	}

	var all []migration

	for _, set := range append([]fs.FS{mine}, sets...) {
		files, err := list(set, folder)
		if err != nil {
			return Migrations{}, fmt.Errorf("%w: %w", ErrMigration, err)
		}

		all = append(all, files...)
	}

	slices.SortStableFunc(all, func(a, b migration) int {
		return cmp.Compare(a.version, b.version)
	})

	for index := 1; index < len(all); index++ {
		if first, second := all[index-1], all[index]; first.version == second.version {
			return Migrations{}, fmt.Errorf("%w: %s and %s have one time",
				ErrMigration, path.Base(first.name), path.Base(second.name))
		}
	}

	return Migrations{postgres: postgres, files: all}, nil
}

var errName = errors.New("isn't YYYYMMDDHHMMSS_name.sql, with a time in UTC")

// list returns the files of one set's folder.
func list(set fs.FS, folder string) ([]migration, error) {
	entries, err := fs.ReadDir(set, folder)
	if err != nil {
		return nil, fmt.Errorf("a set has no files: %w", err)
	}

	files := make([]migration, 0, len(entries))

	for _, entry := range entries {
		parts := fileName.FindStringSubmatch(entry.Name())
		if parts == nil {
			return nil, fmt.Errorf("%s %w", entry.Name(), errName)
		}

		_, err = time.Parse(timeInName, parts[1])
		if err != nil {
			return nil, fmt.Errorf("%s %w: %w", entry.Name(), errName, err)
		}

		version, _ := strconv.ParseInt(parts[1], 10, 64) // Digits of a time always convert.
		files = append(files, migration{version, set, path.Join(folder, entry.Name()), entry})
	}

	return files, nil
}

// Migrate applies each file that the database has no row for, in the order of the
// files' times. Each file commits together with its row, so a call that fails can
// leave the files before the failed one applied, and the next call goes on from
// them.
//
// The caller holds a lock that keeps every other server from migrating until
// Migrate returns. goose has none for SQLite.
func Migrate(ctx context.Context, pool *sql.DB, migrations Migrations) error {
	// goose can need a connection that the pool doesn't have yet. No migration has
	// failed then, and the error can have the database's address.
	err := pool.PingContext(ctx)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}

	// Only a database that's too old has files to apply.
	err = Compare(ctx, pool, migrations)
	if !errors.Is(err, ErrTooOld) {
		return err
	}

	err = apply(ctx, pool, migrations)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMigration, err)
	}

	return nil
}

// apply lets goose run the files that have no row. An error of a file names it,
// and has the database's reason without the SQL.
func apply(ctx context.Context, pool *sql.DB, migrations Migrations) error {
	dialect := goose.DialectSQLite3
	if migrations.postgres {
		dialect = goose.DialectPostgres
	}

	// Closing the provider would close the pool.
	provider, err := goose.NewProvider(dialect, pool, migrations,
		goose.WithAllowOutofOrder(true), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	_, err = provider.Up(ctx)

	if partial, ok := errors.AsType[*goose.PartialError](err); ok {
		return fmt.Errorf("%s: %w", path.Base(partial.Failed.Source.Path), partial.Err)
	}

	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}

// Compare returns nil if the database has a row for each file, and no other row.
// A row without a file makes the database too new, also if a file has no row,
// because a newer afakt wrote it. A file without a row makes it too old.
func Compare(ctx context.Context, database Querier, migrations Migrations) error {
	applied, err := appliedVersions(ctx, database, migrations.postgres)
	if err != nil {
		return fmt.Errorf("read migration records: %w", err)
	}

	for _, version := range applied {
		if !migrations.has(version) {
			return fmt.Errorf("%w (it has migration %d, which this afakt doesn't)",
				ErrTooNew, version)
		}
	}

	for _, file := range migrations.files {
		if !slices.Contains(applied, file.version) {
			return fmt.Errorf("%w (it lacks migration %d)", ErrTooOld, file.version)
		}
	}

	return nil
}

// appliedVersions returns the versions that goose has recorded, the newest first.
// A database without goose's table has none.
func appliedVersions(ctx context.Context, database Querier, postgres bool) ([]int64, error) {
	// Selecting from a missing table would log an error on PostgreSQL's server at
	// each look.
	exists := `SELECT count(*) > 0 FROM sqlite_schema WHERE name = 'goose_db_version'`
	if postgres {
		exists = `SELECT to_regclass('goose_db_version') IS NOT NULL`
	}

	var recorded bool

	err := database.QueryRowContext(ctx, exists).Scan(&recorded)
	if err != nil || !recorded {
		return nil, errors.Join(err)
	}

	// goose's own first row has version 0.
	const query = `SELECT version_id FROM goose_db_version
		WHERE version_id > 0 ORDER BY version_id DESC`

	rows, err := database.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var versions []int64

	for rows.Next() {
		var version int64

		err = rows.Scan(&version)
		if err != nil {
			return nil, fmt.Errorf("list versions: %w", err)
		}

		versions = append(versions, version)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}

	return versions, nil
}
