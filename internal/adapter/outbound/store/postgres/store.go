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
	"github.com/jackc/pgx/v5/stdlib"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
)

// Store persists workloads and their messages.
type Store = records.Store

// openTimeout bounds a server's wait for the database and for its turn to
// migrate. pollInterval separates the looks at a database that isn't ready.
const openTimeout, pollInterval = time.Minute, time.Second

// Open opens the database and applies its migrations. Only the server calls it;
// every other program calls Await.
func Open(ctx context.Context, path string) (Store, error) {
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()

	store, err := records.Open(ctx, "pgx", path, func(*sql.DB) error {
		return migrateDatabase(ctx, path)
	})
	if err != nil {
		return Store{}, fmt.Errorf("open postgres: %w", err)
	}

	return store, nil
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

	files, err := migrationFiles()
	if err != nil {
		return err
	}

	return await(ctx, database, len(files), wait)
}

// A database that's too old or out of reach may become ready, so only those wait.
func await(ctx context.Context, database *sql.DB, latest int, wait time.Duration) error {
	bounded, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	var last error

	for {
		err := checkVersion(bounded, database, latest)
		if err == nil || final(err) {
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

func final(err error) bool {
	return errors.Is(err, records.ErrTooNew) || errors.Is(err, records.ErrMigration) ||
		errors.Is(err, records.ErrOutdated)
}

func checkVersion(ctx context.Context, database *sql.DB, latest int) error {
	err := records.CheckRecorded(ctx, database, outdated)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	_, err = compare(ctx, database, latest)

	return err
}

// compare returns the recorded version, with an error unless it's latest.
func compare(ctx context.Context, database querier, latest int) (int, error) {
	version, dirty, err := recordedVersion(ctx, database)

	switch {
	case err != nil:
	case dirty:
		err = fmt.Errorf("%w", records.Dirty(version))
	case version < latest:
		err = fmt.Errorf("%w (database %d, afakt %d)", records.ErrTooOld, version, latest)
	case version > latest:
		err = fmt.Errorf("%w (database %d, afakt %d)", records.ErrTooNew, version, latest)
	}

	return version, err
}

// querier is a database or one of its transactions.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// recordedVersion returns zero for a database that no server has migrated.
func recordedVersion(ctx context.Context, database querier) (int, bool, error) {
	var recorded bool

	// Selecting from a missing table would log an error on the server at each look.
	const exists = `SELECT to_regclass('schema_migrations') IS NOT NULL`

	err := database.QueryRowContext(ctx, exists).Scan(&recorded)
	if err != nil {
		return 0, false, fmt.Errorf("check migration record: %w", err)
	}

	if !recorded {
		return 0, false, nil
	}

	var (
		version int
		dirty   bool
	)

	const query = "SELECT version, dirty FROM schema_migrations"

	err = database.QueryRowContext(ctx, query).Scan(&version, &dirty)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("read migration record: %w", err)
	}

	return version, dirty, nil
}

const outdated = `SELECT to_regclass('events') IS NOT NULL
	AND to_regclass('schema_migrations') IS NULL`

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

func migrateDatabase(ctx context.Context, path string) error {
	database, err := openOwn(path)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	err = records.CheckRecorded(ctx, database, outdated)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	files, err := migrationFiles()
	if err != nil {
		return err
	}

	return migrate(ctx, database, files)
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
	if final(err) {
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
