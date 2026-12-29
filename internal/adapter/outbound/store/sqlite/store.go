// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"

	sqlite3 "modernc.org/sqlite/lib"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists the server's records.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
	migrate := func(database *sql.DB) error {
		return records.Migrate(ctx, database, migrations, records.Dialect{Lock: ""})
	}

	store, err := records.Open(ctx, "sqlite", address(path), workerConflict, migrate)
	if err != nil {
		return Store{}, fmt.Errorf("open sqlite: %w", err)
	}

	return store, nil
}

var _ error = (*sqlite.Error)(nil)

// An immediate transaction excludes a competing insert of the same ID.
// The live name is the only other unique key on workers.
func workerConflict(err error) string {
	failure, ok := errors.AsType[*sqlite.Error](err)
	if ok && failure.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return "workers_name_key"
	}

	return ""
}

var errNoFolder = errors.New(
	"the server has no folder for its database: set HOME or AFAKT_STORAGE_ASSETS to an absolute path",
)

// Open opens the database in the folder that [Folder.Acquire] prepared.
func (f Folder) Open(ctx context.Context) (Store, string, error) {
	if f.State == "" {
		return Store{}, "", errNoFolder
	}

	path := filepath.Join(f.State, databaseFile)

	store, err := Open(ctx, path)
	if err != nil {
		return store, "", fmt.Errorf("open store %s: %w", path, err)
	}

	return store, path, nil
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

	// Each transaction takes the write lock at its beginning, so that servers
	// migrate in turn. One that read first and then wrote could fail at once.
	return path + separator + durable +
		"&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
}
