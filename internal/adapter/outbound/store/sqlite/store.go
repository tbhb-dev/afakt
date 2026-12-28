// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // Register the database/sql driver.

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists workloads and their messages.
type Store = records.Store

// Open opens the database and applies its migrations.
func Open(ctx context.Context, path string) (Store, error) {
	store, err := records.Open(ctx, "sqlite", address(path), func(database *sql.DB) error {
		return records.Migrate(ctx, database, migrations, records.Dialect{Lock: ""})
	})
	if err != nil {
		return Store{}, fmt.Errorf("open sqlite: %w", err)
	}

	return store, nil
}

// Open opens the database in the folder, or one in memory if the server keeps nothing. It
// returns the path of the database file, or "" for the one in memory. It needs the folder
// that [Folder.Acquire] made, and doesn't check it again.
func (f Folder) Open(ctx context.Context) (Store, string, error) {
	path := ":memory:"

	if f.State != "" {
		path = filepath.Join(f.State, databaseFile)
	}

	store, err := Open(ctx, path)
	if err != nil {
		return store, "", fmt.Errorf("open store %s: %w", path, err)
	}

	if f.State == "" {
		path = ""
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
