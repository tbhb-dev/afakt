// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"

	sqlite3 "modernc.org/sqlite/lib"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// Open opens the database and applies the migrations of each set.
func Open(ctx context.Context, path string, migrations ...fs.FS) (*database.DB, error) {
	files, err := database.Collect(false, migrations...)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	driver := database.Driver{Name: "sqlite", Postgres: false, Repeated: repeated}

	opened, err := database.Open(ctx, driver, address(path), func(pool *sql.DB) error {
		lock, err := lockMigrations(ctx, path)
		if err != nil {
			return err
		}
		defer func() { _ = lock.Unlock() }()

		return database.Migrate(ctx, pool, files)
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	return opened, nil
}

var _ error = (*sqlite.Error)(nil)

// SQLite doesn't name the constraint of a repeated key.
func repeated(err error) (string, bool) {
	failure, ok := errors.AsType[*sqlite.Error](err)

	return "", ok && (failure.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE ||
		failure.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}

var errNoFolder = errors.New(
	"the server has no folder for its database: set HOME or AFAKT_STORAGE_ASSETS to an absolute path",
)

// Open opens the database in the folder that [Folder.Acquire] prepared, and
// returns its path too.
func (f Folder) Open(ctx context.Context, migrations ...fs.FS) (*database.DB, string, error) {
	if f.State == "" {
		return nil, "", errNoFolder
	}

	path := filepath.Join(f.State, databaseFile)

	db, err := Open(ctx, path, migrations...)
	if err != nil {
		return nil, "", fmt.Errorf("open database %s: %w", path, err)
	}

	return db, path, nil
}

// address adds the settings of each connection to a path, which can have some of
// its own.
func address(path string) string {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}

	// With these, a commit survives a power failure. Otherwise, SQLite doesn't wait
	// for the end of its journal, or for the disk's own cache on macOS. The driver
	// takes the first _synchronous, so that a test's path can turn it off.
	const durable = "_synchronous=extra&_pragma=fullfsync(1)"

	// Each transaction takes the write lock at its beginning. One that read first
	// and then wrote could fail at once.
	return path + separator + durable +
		"&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
}
