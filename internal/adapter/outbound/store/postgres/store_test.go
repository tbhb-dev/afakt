// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

// emptySchema creates a schema, which stands for a database, and returns a
// connection string for its owner, who isn't a superuser.
func emptySchema(t *testing.T) string {
	t.Helper()

	dsn := os.Getenv("AFAKT_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set AFAKT_TEST_POSTGRES to a keyword connection string")
	}

	admin := storetest.OpenSQL(t, "pgx", dsn)
	name := fmt.Sprintf("store_%d", time.Now().UnixNano())

	create := "CREATE ROLE " + name + " LOGIN; CREATE SCHEMA AUTHORIZATION " + name // #nosec G202 -- The name is a number.

	_, err := admin.ExecContext(t.Context(), create)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		drop := "DROP SCHEMA " + name + " CASCADE; DROP ROLE " + name // #nosec G202 -- The name is a number.

		_, err := admin.ExecContext(context.Background(), drop)
		if err != nil {
			t.Error(err)
		}
	})

	// The new role has no database of its own, so name the admin's.
	var database string

	err = admin.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&database)
	if err != nil {
		t.Fatal(err)
	}

	return dsn + " dbname=" + database + " user=" + name + " search_path=" + name
}

// open goes through Connect, which must report schema errors.
func open(ctx context.Context, path string) error {
	store, err := postgres.Connect(ctx, path, "")
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	return errors.Join(store.Close())
}

func TestStore(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)

	store, err := postgres.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := store.Close()
		if err != nil {
			t.Error(err)
		}
	})

	database := storetest.OpenSQL(t, "pgx", path)

	storetest.Workloads(t, store, store, database, true)
	storetest.Outbox(t, store, store, database, true)
	storetest.SecretAudit(t, store, database)
	storetest.Secrets(t, store, store, database)
}

func TestMigrations(t *testing.T) {
	t.Parallel()

	storetest.Migrations(t, func(t *testing.T) (func() error, *sql.DB) {
		t.Helper()

		path := emptySchema(t)

		return func() error { return open(t.Context(), path) }, storetest.OpenSQL(t, "pgx", path)
	})
}

func TestConcurrentOpen(t *testing.T) {
	t.Parallel()

	for range 5 {
		path := emptySchema(t)
		start, results := make(chan struct{}), make(chan error)

		const servers = 2
		for range servers {
			go func() {
				<-start

				results <- open(t.Context(), path)
			}()
		}

		close(start)

		for range servers {
			err := <-results
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
