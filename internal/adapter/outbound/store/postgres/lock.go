// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/domain/ownership"
)

const (
	// lockTimeout bounds each exchange on the lock's connection.
	lockTimeout = 5 * time.Second
	// lockWait is how long a start waits while another server holds the lock. PostgreSQL
	// drops a dead holder after 40 seconds (tcp_user_timeout in takeLock), so it's 45.
	lockWait = 45 * time.Second
	// lockPause is the time between two tries.
	lockPause = time.Second
)

var errPooled = errors.New("the server's lock needs a connection to PostgreSQL without a pooler")

// Direct takes the server's lock over DirectURL, or else over URL, the address for all
// other work. PasswordFile can hold the password for both.
type Direct struct {
	DirectURL, URL, PasswordFile string
	Log                          *slog.Logger
	wait                         time.Duration // Zero means lockWait. Only tests set it.
}

// Open connects to the database over URL for all other work. It returns no path, because
// the database isn't a file of the server. It's what [records.Connect] takes.
func (d Direct) Open(ctx context.Context) (Store, string, error) {
	store, err := Connect(ctx, d.URL, d.PasswordFile)

	return store, "", err
}

// Acquire takes the lock that keeps a second server off the database, and waits a while
// for one that's held. It returns none if the operator named only a URL, and that one
// reaches a pooler. If ctx ends the wait, the error wraps [records.ErrStopped]. It's an
// [app.Acquire].
//
//nolint:ireturn // The lock of a session, or none behind a pooler.
func (d Direct) Acquire(ctx context.Context) (app.Lock, string, error) {
	lock, err := d.awaitLock(ctx)
	if d.DirectURL == "" && errors.Is(err, errPooled) {
		d.Log.WarnContext(ctx,
			"secrets unavailable behind a pooler: set AFAKT_POSTGRES_DIRECT_URL")

		return nil, "", nil
	}

	if err != nil {
		return nil, "", fmt.Errorf("AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: %w", err)
	}

	return lock, "", nil
}

// awaitLock takes the lock, and tries again while another server holds it.
func (d Direct) awaitLock(ctx context.Context) (*serverLock, error) {
	address := cmp.Or(d.DirectURL, d.URL)

	lock, err := lockServer(ctx, address, d.PasswordFile)
	if !errors.Is(err, ownership.ErrServerRunning) {
		return lock, err
	}

	d.Log.InfoContext(ctx,
		"another server has the lock on this database: waiting up to 45 seconds for it")

	end := time.After(cmp.Or(d.wait, lockWait))

	for errors.Is(err, ownership.ErrServerRunning) {
		select {
		case <-end:
			return nil, err
		case <-ctx.Done(): // The try below then fails at once.
		case <-time.After(lockPause):
		}

		lock, err = lockServer(ctx, address, d.PasswordFile)
	}

	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", records.ErrStopped, err)
	}

	return lock, err
}

// lockServer takes a session advisory lock. The address must reach PostgreSQL directly:
// a pooler would hand the session, and the lock with it, to other clients.
func lockServer(ctx context.Context, address, passwordFile string) (*serverLock, error) {
	address, err := withPassword(address, passwordFile)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, lockTimeout)
	defer cancel()

	connection, err := pgx.Connect(ctx, address)
	if err != nil {
		return nil, errConnect
	}

	err = takeLock(ctx, connection)
	if err != nil {
		_ = connection.Close(ctx)

		return nil, fmt.Errorf("lock server: %w", err)
	}

	return &serverLock{mutex: sync.Mutex{}, connection: connection}, nil
}

func takeLock(ctx context.Context, connection *pgx.Conn) error {
	var backend uint32

	// A prepared statement would stay on a pooler's connection, and fail the next start.
	const pid, unprepared = "SELECT pg_backend_pid()", pgx.QueryExecModeExec

	err := connection.QueryRow(ctx, pid, unprepared).Scan(&backend)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	// A pooler gives its clients process IDs of its own.
	if backend != connection.PgConn().PID() {
		return errPooled
	}

	// The lock lasts as long as the session. The role's timeout mustn't end an
	// idle one, and PostgreSQL has to notice within a minute that a holder's
	// machine or network is gone.
	_, err = connection.Exec(ctx, `SET idle_session_timeout = 0;
		SET tcp_keepalives_idle = 10; SET tcp_keepalives_interval = 10;
		SET tcp_keepalives_count = 3; SET tcp_user_timeout = 40000`)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	var taken bool

	// Each schema has its own server, as it takes its own turns to migrate.
	const lock = `SELECT pg_try_advisory_lock(
		hashtextextended('afakt.server.' || current_schema(), 0))`

	err = connection.QueryRow(ctx, lock).Scan(&taken)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	if !taken {
		return fmt.Errorf("%w: another afakt server uses this database", ownership.ErrServerRunning)
	}

	return nil
}

type serverLock struct {
	mutex      sync.Mutex // A connection takes one query at a time.
	connection *pgx.Conn
}

// Held asks the session that took the lock to answer, which proves that it had
// the lock until then. A connection that fails stays closed.
func (l *serverLock) Held(ctx context.Context) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	// A caller that gives up mustn't break the connection, which holds the lock.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lockTimeout)
	defer cancel()

	err := l.connection.Ping(ctx)
	if err != nil {
		_ = l.connection.Close(ctx)

		return ownership.ErrServerLockLost
	}

	return nil
}

// Release unlocks before it closes, so that the lock is free when it returns.
func (l *serverLock) Release() error {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	if l.connection.IsClosed() {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	defer cancel()

	_, err := l.connection.Exec(ctx, "SELECT pg_advisory_unlock_all()")

	err = errors.Join(err, l.connection.Close(ctx))
	if err != nil {
		return fmt.Errorf("release the server's lock: %w", err)
	}

	return nil
}
