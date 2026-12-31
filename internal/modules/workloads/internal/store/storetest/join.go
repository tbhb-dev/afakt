// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto"
	"database/sql"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// serverVersion is the version of the servers of these checks.
const serverVersion = "test"

// joinConnections is what each server's pool has at most on PostgreSQL.
const joinConnections = 16

// joinClock is a clock that a check sets, so that none waits for a token's end.
type joinClock struct {
	mu sync.Mutex
	at time.Time
}

func newJoinClock() *joinClock {
	return &joinClock{mu: sync.Mutex{}, at: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
}

func (c *joinClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.at
}

func (c *joinClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.at = c.at.Add(by)
}

// joining is what the checks of worker tokens and the join share.
type joining struct {
	// columns is the query for the names of the columns of worker_tokens.
	columns string
	// newKey makes a lasting key, which only a test file may do.
	newKey        func(*testing.T) crypto.PublicKey
	first, second *Server
	database      *sql.DB
	clock         *joinClock
	joins         *app.Joins
}

// Joins checks worker tokens and the join on an empty database.
func Joins(t *testing.T, fresh Database, newKey func(*testing.T) crypto.PublicKey) {
	t.Helper()

	first, second := fresh.Open(t), fresh.Open(t)
	columns := "SELECT name FROM pragma_table_info('worker_tokens')"

	if fresh.Driver == postgresDriver {
		columns = `SELECT column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'worker_tokens'`

		// PostgreSQL has 97 places for all tests, fewer than the joins at once
		// would take.
		first.database.LimitConnections(joinConnections)
		second.database.LimitConnections(joinConnections)
	}

	clock := newJoinClock()
	suite := &joining{
		first: first, second: second, database: OpenSQL(t, fresh.Driver, fresh.Path),
		columns: columns, clock: clock, joins: app.NewJoins(first.Store, clock.now), newKey: newKey,
	}

	for _, check := range []struct {
		name string
		run  func(*testing.T, *joining)
	}{
		{"columns", tokenColumns},
		{"a new token", newToken},
		{"tokens", tokenList},
		{"one token at once", oneTokenAtOnce},
		{"one key at once", oneKeyAtOnce},
		{"one name at once", oneNameAtOnce},
		{"a failed join", failedJoin},
		{"a removed worker", removedWorker},
		{"no takeover", noTakeover},
		{"the end of a token", tokenEnd},
		{"sequences", joinSequences},
		{"the new worker", newWorker}, // Last, because its workload stays.
	} {
		t.Run(check.name, func(t *testing.T) {
			suite.empty(t.Context(), t.Fatal)
			check.run(t, suite)
		})
	}
}

func (suite *joining) empty(ctx context.Context, fail func(...any)) {
	for _, statement := range []string{"DELETE FROM worker_tokens", "DELETE FROM workers"} {
		_, err := suite.database.ExecContext(ctx, statement)
		if err != nil {
			fail(err)
		}
	}
}

func (suite *joining) token(t *testing.T) workloads.WorkerToken {
	t.Helper()

	token, err := suite.joins.CreateToken(t.Context())
	must(t, err)

	return token
}

func (suite *joining) join(t *testing.T, request workloads.Join) workloads.WorkerRecord {
	t.Helper()

	worker, err := suite.joins.Join(t.Context(), request)
	must(t, err)

	return worker
}

func (suite *joining) refused(t *testing.T, request workloads.Join, want error) {
	t.Helper()

	worker, err := suite.joins.Join(t.Context(), request)
	wantError(t, err, want)

	if worker.ID != "" {
		t.Errorf("a refused join returned the worker %s", worker.ID)
	}
}

// count returns the number of rows that a query counts.
func (suite *joining) count(t *testing.T, query string) int {
	t.Helper()

	var found int

	must(t, suite.database.QueryRowContext(t.Context(), query).Scan(&found))

	return found
}

const (
	allWorkers = "SELECT count(*) FROM workers"
	usedRows   = "SELECT count(*) FROM worker_tokens WHERE used_at IS NOT NULL"
)

func joinRequest(tokenID string, key crypto.PublicKey, name string) workloads.Join {
	return workloads.Join{
		TokenID: tokenID, LastingKey: key, Name: name, Version: serverVersion,
		OS: macOS, Architecture: macArch, Hypervisor: "vz",
	}
}
