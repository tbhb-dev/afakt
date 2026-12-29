// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists the server's records.
type Store = records.Store

// openTimeout bounds a server's wait for the database and for its turn to
// migrate. pollInterval separates the looks at a database that isn't ready.
const openTimeout, pollInterval = time.Minute, time.Second

// Open opens the database and applies its migrations. Only the server calls it;
// every other program calls Await.
func Open(ctx context.Context, path string) (Store, error) {
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()

	store, err := records.Open(ctx, "pgx", path, workerConflict, func(*sql.DB) error {
		return migrateDatabase(ctx, path)
	})
	if err != nil {
		return Store{}, fmt.Errorf("open postgres: %w", err)
	}

	return store, nil
}

var _ error = (*pgconn.PgError)(nil)

func workerConflict(err error) string {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	if ok && failure.Code == "23505" {
		return failure.ConstraintName
	}

	return ""
}

// Await waits, for no longer than wait, until the database records the version
// that this program was built for. It takes no lock and writes nothing.
func Await(ctx context.Context, address, passwordFile string, wait time.Duration) error {
	address, err := withPassword(address, passwordFile)
	if err != nil {
		return err
	}

	database, err := openOwn(address)
	if err != nil {
		return errConnect
	}
	defer func() { _ = database.Close() }()

	return await(ctx, database, len(records.Files(migrations)), wait)
}

// A database that's too old or out of reach may become ready, so only those wait.
func await(ctx context.Context, database *sql.DB, latest int, wait time.Duration) error {
	bounded, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	var last error

	// ast-grep-ignore: fault-handling-003 -- Waits for the server to migrate the database, up to the caller's limit.
	for {
		err := checkVersion(bounded, database, latest)
		if err == nil || errors.Is(err, records.ErrTooNew) {
			return err
		}

		// A look that the time limit cut off says less than the one before it.
		if bounded.Err() == nil || last == nil {
			last = err
		}

		select {
		case <-bounded.Done():
			if ctx.Err() == nil && errors.Is(last, records.ErrTooOld) {
				return last
			}

			// A stop shows in ctx.Err; anything else is out of reach.
			return errors.Join(errConnect, ctx.Err())
		case <-time.After(pollInterval):
		}
	}
}

func checkVersion(ctx context.Context, database *sql.DB, latest int) error {
	var recorded bool

	// Selecting from a missing table would log an error on the server at each look.
	const exists = `SELECT to_regclass('schema_migrations') IS NOT NULL`

	err := database.QueryRowContext(ctx, exists).Scan(&recorded)
	if err != nil {
		return fmt.Errorf("check migration record: %w", err)
	}

	if !recorded {
		return fmt.Errorf("%w (database 0, afakt %d)", records.ErrTooOld, latest)
	}

	_, err = records.Compare(ctx, database, latest)

	return err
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

// migrateDatabase holds the lock for one transaction. PgBouncer in transaction
// mode can release a session's lock on another connection.
func migrateDatabase(ctx context.Context, path string) error {
	database, err := openOwn(path)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	// Each schema takes its own turns.
	const lock = `SELECT pg_advisory_xact_lock(
		hashtextextended('afakt.migrate.' || current_schema(), 0))`

	return records.Migrate(ctx, database, migrations, records.Dialect{Lock: lock})
}

// Connect opens the configured database for the server without exposing
// credentials in errors.
func Connect(ctx context.Context, address, passwordFile string) (Store, error) {
	address, err := withPassword(address, passwordFile)
	if err != nil {
		return Store{}, err
	}

	// Schema errors carry no address, and the operator has to act on them.
	store, err := Open(ctx, address)
	if errors.Is(err, records.ErrTooNew) || errors.Is(err, records.ErrMigration) {
		return Store{}, err
	}

	if err != nil {
		return Store{}, errConnect
	}

	return store, nil
}

func withPassword(address, passwordFile string) (string, error) {
	if passwordFile == "" {
		return address, nil
	}

	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errConnect
	}

	data, err := os.ReadFile(passwordFile) // #nosec G304 -- Operator-provided secret path.
	if err != nil {
		return "", fmt.Errorf("AFAKT_POSTGRES_PASSWORD_FILE: %w", err)
	}

	query := parsed.Query()
	query.Set("password", strings.TrimRight(string(data), "\r\n"))
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

var errConnect = errors.New("cannot open PostgreSQL database")
