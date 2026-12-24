// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// Copy writes the database at the absolute path from to the new file target. A
// server can go on using the database meanwhile.
func Copy(ctx context.Context, from, target string) error {
	path := filepath.ToSlash(from)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // A URL has one before the drive letter of Windows, too.
	}

	// The mode rw never makes a new database. Unlike ro, it can finish the journal
	// that a killed server left.
	source := url.URL{ //nolint:exhaustruct_v5 // A file has no other parts.
		Scheme: "file", Path: path, RawQuery: "mode=rw&_pragma=busy_timeout(5000)",
	}

	// The errors name the path alone, because a command redacts one with a query.
	database, err := sql.Open("sqlite", source.String())
	if err != nil {
		return fmt.Errorf("copy database %s: %w", from, err)
	}

	_, err = database.ExecContext(ctx, "VACUUM INTO ?", target)

	err = errors.Join(err, database.Close())
	if err != nil {
		return fmt.Errorf("copy database %s: %w", from, err)
	}

	return nil
}
