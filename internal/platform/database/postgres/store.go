// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// openTimeout bounds a server's wait for the database and for its turn to
// migrate. pollInterval separates the looks at a database that isn't ready.
const openTimeout, pollInterval = time.Minute, time.Second

// Open opens the database and applies the migrations of each set. Only the
// server calls it; every other program calls Await.
func Open(ctx context.Context, path string, migrations ...fs.FS) (*database.DB, error) {
	files, err := database.Collect(true, migrations...)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()

	driver := database.Driver{Name: "pgx", Postgres: true, Repeated: repeated}

	opened, err := database.Open(ctx, driver, path, func(*sql.DB) error {
		return migrateDatabase(ctx, path, files)
	})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	return opened, nil
}

var _ error = (*pgconn.PgError)(nil)

func repeated(err error) (string, bool) {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	if ok && failure.Code == "23505" {
		return failure.ConstraintName, true
	}

	return "", false
}

// Await waits, for no longer than wait, until the database records each migration
// of each set. It takes no lock and writes nothing.
func Await(
	ctx context.Context, address, passwordFile string, wait time.Duration, migrations ...fs.FS,
) error {
	files, err := database.Collect(true, migrations...)
	if err != nil {
		return fmt.Errorf("await postgres: %w", err)
	}

	address, err = withPassword(address, passwordFile)
	if err != nil {
		return err
	}

	pool, err := openOwn(address)
	if err != nil {
		return errConnect
	}
	defer func() { _ = pool.Close() }()

	return await(ctx, pool, files, wait)
}

// A database that's too old or out of reach may become ready, so only those wait.
func await(
	ctx context.Context, pool *sql.DB, files database.Migrations, wait time.Duration,
) error {
	bounded, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	var last error

	for range looks(bounded, pollInterval) {
		err := database.Compare(bounded, pool, files)
		if err == nil || errors.Is(err, database.ErrTooNew) {
			return err
		}

		// A look that the time limit cut off says less than the one before it.
		if bounded.Err() == nil || last == nil {
			last = err
		}
	}

	if ctx.Err() == nil && errors.Is(last, database.ErrTooOld) {
		return last
	}

	// A stop shows in ctx.Err; anything else is out of reach.
	return errors.Join(errConnect, ctx.Err())
}

// looks yields at once, and then after each interval, until ctx ends.
func looks(ctx context.Context, interval time.Duration) iter.Seq[struct{}] {
	return func(yield func(struct{}) bool) {
		for yield(struct{}{}) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(interval):
			}
		}
	}
}

// openOwn opens a pool that leaves no prepared statement on a connection, which
// PgBouncer in transaction mode can hand to another program.
func openOwn(path string) (*sql.DB, error) {
	config, err := pgx.ParseConfig(path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	config.DefaultQueryExecMode = pgx.QueryExecModeExec

	return stdlib.OpenDB(*config), nil
}

// migrateDatabase holds the lock in a transaction, beside those of the
// migrations. PgBouncer in transaction mode can release a session's lock on
// another connection.
func migrateDatabase(ctx context.Context, path string, files database.Migrations) error {
	pool, err := openOwn(path)
	if err != nil {
		return err
	}
	defer func() { _ = pool.Close() }()

	// No migration has failed yet, and the error can have the database's address.
	holder, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	// The transaction writes nothing, and its end frees the lock.
	defer func() { _ = holder.Rollback() }()

	// Each schema takes its own turns. The transaction is idle while the
	// migrations run, which the role's time limits mustn't end.
	const lock = `SET LOCAL idle_in_transaction_session_timeout = 0;
		SET LOCAL transaction_timeout = 0;
		SELECT pg_advisory_xact_lock(
			hashtextextended('afakt.migrate.' || current_schema(), 0))`

	_, err = holder.ExecContext(ctx, lock)
	if err != nil {
		return fmt.Errorf("%w: %w", database.ErrMigration, err)
	}

	return database.Migrate(ctx, pool, files)
}

// Connect opens the configured database for the server without exposing
// credentials in errors.
func Connect(
	ctx context.Context, address, passwordFile string, migrations ...fs.FS,
) (*database.DB, error) {
	address, err := withPassword(address, passwordFile)
	if err != nil {
		return nil, err
	}

	// Schema errors carry no address, and the operator has to act on them.
	opened, err := Open(ctx, address, migrations...)
	if errors.Is(err, database.ErrTooNew) || errors.Is(err, database.ErrMigration) {
		return nil, err
	}

	if err != nil {
		return nil, errConnect
	}

	return opened, nil
}

func withPassword(address, passwordFile string) (string, error) {
	if passwordFile == "" {
		return address, nil
	}

	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errConnect
	}

	data, err := os.ReadFile(filepath.Clean(passwordFile))
	if err != nil {
		return "", fmt.Errorf("AFAKT_POSTGRES_PASSWORD_FILE: %w", err)
	}

	query := parsed.Query()
	query.Set("password", strings.TrimRight(string(data), "\r\n"))
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

var errConnect = errors.New("cannot open PostgreSQL database")
