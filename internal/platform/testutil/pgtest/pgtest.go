// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pgtest gives each test a schema of its own, on a PostgreSQL that
// already runs. AFAKT_TEST_POSTGRES has its connection string, and without it a
// test skips.
package pgtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"io/fs"
	"math"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/events"
)

// Address creates a schema, which stands for a database, and returns a
// connection string for its owner, who isn't a superuser.
func Address(tb testing.TB) string {
	tb.Helper()

	dsn := os.Getenv("AFAKT_TEST_POSTGRES")
	if dsn == "" {
		tb.Skip("set AFAKT_TEST_POSTGRES to a keyword connection string")
	}

	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		tb.Fatal(err)
	}

	// Cleanups run from the last to the first, so this one closes after the drop.
	tb.Cleanup(func() { _ = admin.Close() })

	number, err := rand.Int(rand.Reader, big.NewInt(math.MaxInt64))
	if err != nil {
		tb.Fatal(err)
	}

	name := "store_" + number.String()
	// DDL takes no parameters, so the name goes in as a quoted identifier.
	quoted := pgx.Identifier{name}.Sanitize()
	named := func(statement string) string { return strings.ReplaceAll(statement, "$name", quoted) }

	_, err = admin.ExecContext(tb.Context(),
		named("CREATE ROLE $name LOGIN; CREATE SCHEMA AUTHORIZATION $name"))
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		_, err := admin.ExecContext(context.Background(),
			named("DROP SCHEMA $name CASCADE; DROP ROLE $name"))
		if err != nil {
			tb.Error(err)
		}
	})

	// The new role has no database of its own, so name the admin's.
	var current string

	err = admin.QueryRowContext(tb.Context(), "SELECT current_database()").Scan(&current)
	if err != nil {
		tb.Fatal(err)
	}

	return dsn + " dbname=" + current + " user=" + name + " search_path=" + name
}

// Open creates a database in a new schema with the migrations of the outbox, of
// the history of records, and of each set, and closes it at the test's end.
func Open(tb testing.TB, migrations ...fs.FS) *database.DB {
	tb.Helper()

	sets := append([]fs.FS{events.Migrations()}, migrations...)

	opened, err := postgres.Open(tb.Context(), Address(tb), sets...)
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		err := opened.Close()
		if err != nil {
			tb.Error(err)
		}
	})

	return opened
}
