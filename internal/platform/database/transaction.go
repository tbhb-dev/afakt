// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
)

// Querier is what runs a module's statements: the pool, or a transaction.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Statements runs a module's statements, on the pool or on a transaction. It
// keeps which one to itself, so no caller can commit or roll back through it.
type Statements struct{ on Querier }

// ExecContext runs a statement that returns no rows.
func (s *Statements) ExecContext(
	ctx context.Context, query string, args ...any,
) (sql.Result, error) {
	return s.on.ExecContext(ctx, query, args...)
}

// QueryContext runs a statement that returns rows.
func (s *Statements) QueryContext(
	ctx context.Context, query string, args ...any,
) (*sql.Rows, error) {
	return s.on.QueryContext(ctx, query, args...)
}

// QueryRowContext runs a statement that returns one row.
func (s *Statements) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return s.on.QueryRowContext(ctx, query, args...)
}

// Handle is one module's way to the database.
type Handle struct {
	db     *DB
	module string
}

var (
	errNoTransaction = errors.New("no transaction is open")
	errOtherModule   = errors.New("another module has a transaction open")
	errPanicked      = errors.New("a nested transaction didn't return")
)

type transactionKey struct{}

// transaction is what a context carries. Once failed isn't nil, the database's
// transaction has ended, and nothing more can commit.
type transaction struct {
	owner  Handle
	tx     *sql.Tx
	mutex  sync.Mutex
	failed error
}

// fail rolls the transaction back at once, so that no statement that follows can
// write. The first reason stays, and later ones join it.
func (t *transaction) fail(reason error) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	switch {
	case t.failed == nil:
		t.failed = reason
	case !errors.Is(t.failed, reason):
		t.failed = errors.Join(t.failed, reason)
	}

	_ = t.tx.Rollback() // It has ended already, after the first call or a commit.
}

func (t *transaction) failure() error {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	return t.failed
}

// commit commits, unless something failed. work is what the outermost function
// returned.
func (t *transaction) commit(work error) error {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	switch {
	case t.failed != nil && errors.Is(work, t.failed):
		return work
	case t.failed != nil:
		return fmt.Errorf("transaction rolled back: %w", errors.Join(work, t.failed))
	case work != nil:
		return work
	}

	err := t.tx.Commit()
	if err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// InTx runs work in a transaction, which the context that work gets carries. It
// commits if work returns no error, and rolls back after an error or a panic.
//
// If the module already has a transaction open, work joins it. An error or a
// panic from such a nested call rolls back the whole transaction, also when the
// outer code handles it: the outer InTx then returns an error that wraps it. If
// another module has a transaction open, InTx returns an error at once, and that
// transaction rolls back.
//
// On PostgreSQL the transaction has READ COMMITTED, whatever the database's
// default is. A stricter level would fail a taken name with an error of its own.
// SQLite's driver ignores the level.
func (h *Handle) InTx(ctx context.Context, work func(context.Context) error) error {
	open, err := h.current(ctx)

	switch {
	case err != nil:
		return err
	case open != nil:
		return open.join(ctx, work)
	}

	options := &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: false}

	tx, err := h.db.pool.BeginTx(ctx, options)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	open = &transaction{owner: *h, tx: tx, mutex: sync.Mutex{}, failed: nil}
	// This rolls back after an error or a panic. It also marks the end for a
	// context that somebody keeps.
	defer open.fail(sql.ErrTxDone)

	return open.commit(work(context.WithValue(ctx, transactionKey{}, open)))
}

// join runs a nested call's work in the open transaction.
func (t *transaction) join(ctx context.Context, work func(context.Context) error) (err error) {
	failed := t.failure()
	if failed != nil {
		return fmt.Errorf("join a transaction that was rolled back or has ended: %w", failed)
	}

	returned := false

	defer func() {
		switch {
		case !returned:
			t.fail(errPanicked)
		case err != nil:
			t.fail(err)
		}
	}()

	err = work(ctx)
	returned = true

	return err
}

// Querier returns the context's transaction if this module opened it, and the
// pool if there's none. So a store that reads inside its own transaction never
// waits for SQLite's one connection. If another module opened the transaction,
// Querier returns an error, and the transaction rolls back.
func (h *Handle) Querier(ctx context.Context) (*Statements, error) {
	open, err := h.current(ctx)

	switch {
	case err != nil:
		return nil, err
	case open != nil:
		return &Statements{on: open.tx}, nil
	default:
		return &Statements{on: h.db.pool}, nil
	}
}

// Tx returns the transaction that this module has open, and an error without
// one. What must not commit apart from the module's records, such as an event,
// goes through it.
func (h *Handle) Tx(ctx context.Context) (*Statements, error) {
	_, err := h.current(ctx)
	if err != nil {
		return nil, err
	}

	return ForAudit(ctx)
}

// current returns the context's transaction if the handle's module opened it,
// and nil if there's none. Another module's transaction is an error, which also
// rolls that transaction back.
func (h *Handle) current(ctx context.Context) (*transaction, error) {
	open, ok := ctx.Value(transactionKey{}).(*transaction)
	if !ok || open.owner == *h {
		return open, nil
	}

	err := fmt.Errorf("%w: module %q found the one of module %q",
		errOtherModule, h.module, open.owner.module)
	open.fail(err)

	return nil, err
}

// ForAudit returns the context's transaction, whichever module opened it, and an
// error without one. Only the store of the audit module calls it, because an
// audit record commits with the change that it records. No other function
// crosses modules.
func ForAudit(ctx context.Context) (*Statements, error) {
	open, ok := ctx.Value(transactionKey{}).(*transaction)
	if !ok {
		return nil, errNoTransaction
	}

	failed := open.failure()
	if failed != nil {
		return nil, fmt.Errorf("%w: it was rolled back or has ended: %w", errNoTransaction, failed)
	}

	return &Statements{on: open.tx}, nil
}
