// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// atOnce is far more than a refusal needs. A second transaction on SQLite would
// wait for the one connection until it's over.
const atOnce = 10 * time.Second

var errWork = errors.New("the work failed")

// joinedRows is what an outer and a nested call write between them.
const joinedRows = 2

// modules is a database with a table of records and one that stands for an
// outbox, and the handles of two modules.
type modules struct {
	mine, other *database.Handle
	inspect     *sql.DB
}

// left checks how many records and events the database keeps.
func (env modules) left(t *testing.T, records, events int) {
	t.Helper()

	gotRecords := count(t.Context(), t, env.inspect, countRecords)
	gotEvents := count(t.Context(), t, env.inspect, countEvents)

	if gotRecords != records || gotEvents != events {
		t.Errorf("%d records and %d events, want %d and %d", gotRecords, gotEvents, records, events)
	}
}

// write adds a record through the handle.
func write(ctx context.Context, handle *database.Handle, key string) error {
	querier, err := handle.Querier(ctx)
	if err != nil {
		return fmt.Errorf("get querier: %w", err)
	}

	const insert = "INSERT INTO records (id, name) VALUES ($1, $1)"

	_, err = querier.ExecContext(ctx, insert, key)
	if err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}

	return nil
}

// publish adds an event in the module's open transaction.
func publish(ctx context.Context, handle *database.Handle, key string) error {
	tx, err := handle.Tx(ctx)
	if err != nil {
		return fmt.Errorf("get transaction: %w", err)
	}

	_, err = tx.ExecContext(ctx, "INSERT INTO events (record_id) VALUES ($1)", key)
	if err != nil {
		return fmt.Errorf("publish %s: %w", key, err)
	}

	return nil
}

// both writes a record and its event.
func both(ctx context.Context, handle *database.Handle, key string) error {
	return errors.Join(write(ctx, handle, key), publish(ctx, handle, key))
}

// Transactions checks InTx and what finds its transaction.
func Transactions(t *testing.T, empty Empty) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, modules){
		"commits a record with its event":           checkCommit,
		"rolls both back after an error":            checkError,
		"rolls back after a panic":                  checkPanic,
		"joins the module's open transaction":       checkJoin,
		"rolls back after a nested error":           checkNestedError,
		"rolls back after a nested panic":           checkNestedPanic,
		"rolls back while rows are open":            checkOpenRows,
		"refuses another module's InTx":             checkOtherInTx,
		"refuses another module's Querier":          checkOtherQuerier,
		"refuses another module's Tx":               checkOtherTx,
		"has no Tx without a transaction":           checkNoTransaction,
		"gives the audit any module's":              checkAudit,
		"reads inside its own transaction":          checkOwnReads,
		"ends a context that somebody keeps":        checkKept,
		"keeps the transaction to itself":           checkNoControl,
		"reports what fails to begin and to commit": checkDriverFailures,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db, inspect := opened(t, empty, records(), events())
			check(t, modules{mine: db.For("mine"), other: db.For("other"), inspect: inspect})
		})
	}
}

// inTx runs work in the module's transaction, and gives up after atOnce.
func inTx(t *testing.T, handle *database.Handle, work func(context.Context) error) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	err := handle.InTx(ctx, work)
	if ctx.Err() != nil {
		t.Fatalf("waited for %s: %v", atOnce, err)
	}

	return err
}

func checkCommit(t *testing.T, env modules) {
	t.Helper()

	must(t, inTx(t, env.mine, func(ctx context.Context) error { return both(ctx, env.mine, "a") }))
	env.left(t, 1, 1)
}

func checkError(t *testing.T, env modules) {
	t.Helper()

	err := inTx(t, env.mine, func(ctx context.Context) error {
		must(t, both(ctx, env.mine, "a"))

		return errWork
	})
	if !errors.Is(err, errWork) {
		t.Errorf("InTx: %v", err)
	}

	env.left(t, 0, 0)
}

// panics runs work, which has to panic.
func panics(t *testing.T, work func()) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Error("the panic is gone")
		}
	}()

	work()
}

func checkPanic(t *testing.T, env modules) {
	t.Helper()

	panics(t, func() {
		_ = inTx(t, env.mine, func(ctx context.Context) error {
			must(t, both(ctx, env.mine, "a"))
			panic("work")
		})
	})
	env.left(t, 0, 0)
	// The transaction gave its connection back.
	after := func(ctx context.Context) error { return both(ctx, env.other, "b") }
	must(t, inTx(t, env.other, after))
	env.left(t, 1, 1)
}

func checkJoin(t *testing.T, env modules) {
	t.Helper()

	// A second handle of the module joins too.
	joined := func(ctx context.Context) error {
		inner := func(ctx context.Context) error { return both(ctx, env.mine, "b") }

		return env.mine.InTx(ctx, inner)
	}

	err := inTx(t, env.mine, func(ctx context.Context) error {
		must(t, both(ctx, env.mine, "a"))
		must(t, joined(ctx))

		return errWork
	})
	if !errors.Is(err, errWork) {
		t.Errorf("InTx: %v", err)
	}

	env.left(t, 0, 0)

	must(t, inTx(t, env.mine, func(ctx context.Context) error {
		must(t, joined(ctx))

		return both(ctx, env.mine, "a")
	}))
	env.left(t, joinedRows, joinedRows)
}

func checkNestedError(t *testing.T, env modules) {
	t.Helper()

	fail := func(context.Context) error { return errWork }

	for name, handled := range map[string]func(nested error) error{
		"handled":          func(error) error { return nil },
		"passed on":        func(nested error) error { return nested },
		"another returned": func(error) error { return sql.ErrNoRows },
	} {
		err := inTx(t, env.mine, func(ctx context.Context) error {
			must(t, both(ctx, env.mine, "a"))

			nested := env.mine.InTx(ctx, fail)

			// Nothing that follows can write, and nothing else joins.
			err := write(ctx, env.mine, "b")
			if !errors.Is(err, sql.ErrTxDone) {
				t.Errorf("%s: a write after the error: %v", name, err)
			}

			err = env.mine.InTx(ctx, func(context.Context) error {
				t.Errorf("%s: joined a transaction that was rolled back", name)

				return nil
			})
			if !errors.Is(err, errWork) {
				t.Errorf("%s: a second nested InTx: %v", name, err)
			}

			_, err = env.mine.Tx(ctx)
			if !errors.Is(err, errWork) {
				t.Errorf("%s: Tx after the error: %v", name, err)
			}

			return handled(nested)
		})
		if !errors.Is(err, errWork) {
			t.Errorf("%s: InTx: %v, want the nested error", name, err)
		}

		env.left(t, 0, 0)
	}
}

func checkNestedPanic(t *testing.T, env modules) {
	t.Helper()

	err := inTx(t, env.mine, func(ctx context.Context) error {
		must(t, both(ctx, env.mine, "a"))
		panics(t, func() {
			_ = env.mine.InTx(ctx, func(context.Context) error { panic("nested") })
		})

		return nil
	})
	if err == nil {
		t.Error("InTx committed after a nested panic")
	}

	env.left(t, 0, 0)
}

func checkOpenRows(t *testing.T, env modules) {
	t.Helper()

	err := inTx(t, env.mine, func(ctx context.Context) error {
		must(t, both(ctx, env.mine, "a"))
		must(t, both(ctx, env.mine, "b"))

		querier, err := env.mine.Querier(ctx)
		must(t, err)

		rows, err := querier.QueryContext(ctx, "SELECT id FROM records")
		must(t, err)

		defer func() { _ = rows.Close() }()

		for rows.Next() {
			_ = env.mine.InTx(ctx, func(context.Context) error { return errWork })
		}

		_ = rows.Err() // The rollback closed them.

		return nil
	})
	if !errors.Is(err, errWork) {
		t.Errorf("InTx: %v", err)
	}

	env.left(t, 0, 0)
}

// crosses expects another module's call inside a transaction to fail, and the
// transaction to roll back, though its own code handles the error.
func crosses(t *testing.T, env modules, call func(context.Context) error) {
	t.Helper()

	var refused error

	err := inTx(t, env.mine, func(ctx context.Context) error {
		must(t, both(ctx, env.mine, "a"))

		refused = call(ctx)

		return nil
	})

	const want = `another module has a transaction open: module "other" found the one of module "mine"`

	if refused == nil || refused.Error() != want {
		t.Errorf("the other module got %v, want %s", refused, want)
	}

	if err == nil || !errors.Is(err, refused) {
		t.Errorf("InTx: %v, want the refusal", err)
	}

	env.left(t, 0, 0)
}

func checkOtherInTx(t *testing.T, env modules) {
	t.Helper()

	crosses(t, env, func(ctx context.Context) error {
		return env.other.InTx(ctx, func(context.Context) error {
			t.Error("the other module's work ran")

			return nil
		})
	})
}

func checkOtherQuerier(t *testing.T, env modules) {
	t.Helper()

	crosses(t, env, func(ctx context.Context) error {
		querier, err := env.other.Querier(ctx)
		if querier != nil {
			t.Error("the other module got a querier")
		}

		return err
	})
}

func checkOtherTx(t *testing.T, env modules) {
	t.Helper()

	crosses(t, env, func(ctx context.Context) error {
		tx, err := env.other.Tx(ctx)
		if tx != nil {
			t.Error("the other module got the transaction")
		}

		return err
	})
}

func checkNoTransaction(t *testing.T, env modules) {
	t.Helper()

	for name, get := range map[string]func(context.Context) (*database.Statements, error){
		"Tx": env.mine.Tx, "ForAudit": database.ForAudit,
	} {
		tx, err := get(t.Context())
		if tx != nil || err == nil || err.Error() != "no transaction is open" {
			t.Errorf("%s without a transaction: %v, %v", name, tx, err)
		}
	}

	env.left(t, 0, 0)
}

func checkAudit(t *testing.T, env modules) {
	t.Helper()

	audit := func(ctx context.Context) error {
		tx, err := database.ForAudit(ctx)
		must(t, err)

		_, err = tx.ExecContext(ctx, "INSERT INTO events (record_id) VALUES ('audit')")

		return err
	}

	for _, fails := range []error{errWork, nil} {
		err := inTx(t, env.mine, func(ctx context.Context) error {
			must(t, write(ctx, env.mine, "a"))
			must(t, audit(ctx))

			return fails
		})
		if !errors.Is(err, fails) {
			t.Errorf("InTx: %v, want %v", err, fails)
		}
	}

	env.left(t, 1, 1)
}

func checkOwnReads(t *testing.T, env modules) {
	t.Helper()

	must(t, inTx(t, env.mine, func(ctx context.Context) error {
		must(t, write(ctx, env.mine, "a"))

		// On SQLite, the pool would wait here for the transaction's connection.
		querier, err := env.mine.Querier(ctx)
		must(t, err)

		if rows := count(ctx, t, querier, countRecords); rows != 1 {
			t.Errorf("the transaction reads %d records, want 1", rows)
		}

		return nil
	}))

	// Without a transaction, every module has the pool.
	querier, err := env.other.Querier(t.Context())
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	if rows := count(t.Context(), t, querier, countRecords); rows != 1 {
		t.Errorf("the pool reads %d records, want 1", rows)
	}
}

func checkKept(t *testing.T, env modules) {
	t.Helper()

	keeper := make(chan context.Context, 1)

	must(t, inTx(t, env.mine, func(ctx context.Context) error {
		keeper <- context.WithoutCancel(ctx)

		return nil
	}))

	kept := <-keeper

	err := env.mine.InTx(kept, func(context.Context) error {
		t.Error("joined a transaction that has ended")

		return nil
	})
	if !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("InTx: %v", err)
	}

	err = write(kept, env.mine, "a")
	if !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("a write: %v", err)
	}

	_, err = env.mine.Tx(kept)
	if !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("Tx: %v", err)
	}

	_, err = env.other.Querier(kept)
	if err == nil {
		t.Error("another module got a querier")
	}

	env.left(t, 0, 0)
}

// No caller can commit or roll back through what a handle hands out.
func checkNoControl(t *testing.T, env modules) {
	t.Helper()

	must(t, inTx(t, env.mine, func(ctx context.Context) error {
		for name, get := range map[string]func(context.Context) (*database.Statements, error){
			"Querier": env.mine.Querier, "Tx": env.mine.Tx, "ForAudit": database.ForAudit,
		} {
			statements, err := get(ctx)
			must(t, err)

			var querier database.Querier = statements

			if _, ok := querier.(*sql.Tx); ok {
				t.Errorf("%s gives the transaction away", name)
			}
		}

		return nil
	}))
}

func checkDriverFailures(t *testing.T, env modules) {
	t.Helper()

	stopped, stop := context.WithCancel(t.Context())
	stop()

	err := env.mine.InTx(stopped, func(context.Context) error {
		t.Error("the work ran without a transaction")

		return nil
	})
	if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "begin transaction: ") {
		t.Errorf("a stopped context: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	err = env.mine.InTx(ctx, func(ctx context.Context) error {
		must(t, both(ctx, env.mine, "a"))
		cancel()

		return nil
	})
	if err == nil || !strings.HasPrefix(err.Error(), "commit transaction: ") {
		t.Errorf("a stop before the commit: %v", err)
	}

	env.left(t, 0, 0)
}
