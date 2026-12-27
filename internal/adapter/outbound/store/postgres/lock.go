// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/domain/ownership"
)

// lockTimeout bounds each exchange on the lock's connection.
const lockTimeout = 5 * time.Second

// LockServer takes the session advisory lock that keeps a second server off the
// database. The address must reach PostgreSQL directly: a pooler would hand the
// session, and the lock with it, to other clients.
func LockServer(ctx context.Context, address, passwordFile string) (*ServerLock, error) {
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

	return &ServerLock{mutex: sync.Mutex{}, connection: connection}, nil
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
		return ownership.ErrPooled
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

// ServerLocker takes the lock of the database at Address, with the password in
// PasswordFile if there is one.
type ServerLocker struct{ Address, PasswordFile string }

// Take returns no path, because this lock has no file.
//
//nolint:ireturn // Take has to match Locker, also for PostgreSQL.
func (l ServerLocker) Take(ctx context.Context) (app.Lock, string, error) {
	lock, err := LockServer(ctx, l.Address, l.PasswordFile)
	if err != nil {
		return nil, "", err
	}

	return lock, "", nil
}

// ServerLock is an [app.Lock].
type ServerLock struct {
	mutex      sync.Mutex // A connection takes one query at a time.
	connection *pgx.Conn
}

// Held asks the session that took the lock to answer, which proves that it had
// the lock until then. A connection that fails stays closed.
func (l *ServerLock) Held(ctx context.Context) error {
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
func (l *ServerLock) Release(ctx context.Context) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	if l.connection.IsClosed() {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, lockTimeout)
	defer cancel()

	_, err := l.connection.Exec(ctx, "SELECT pg_advisory_unlock_all()")

	err = errors.Join(err, l.connection.Close(ctx))
	if err != nil {
		return fmt.Errorf("release the server's lock: %w", err)
	}

	return nil
}
