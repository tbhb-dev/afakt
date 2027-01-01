// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the records of workloads and their workers in the
// server's database, SQLite or PostgreSQL. A method locks, reads or writes. What
// to write is for the use cases to ask the domain.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var (
	_ app.Store            = (*Store)(nil)
	_ app.Transactor       = (*Store)(nil)
	_ app.InstanceRows     = (*Store)(nil)
	_ app.ControlNumbers   = (*Store)(nil)
	_ app.ClaimStore       = (*Store)(nil)
	_ app.StopStore        = (*Store)(nil)
	_ app.ReportStore      = (*Store)(nil)
	_ app.ReservationStore = (*Store)(nil)
	_ app.SchedulingStore  = (*Store)(nil)
	_ app.WorkerStore      = (*Store)(nil)
	_ app.ContentRecords   = (*Store)(nil)
	_ app.SweptRecords     = (*Store)(nil)
	_ app.OutputRecords    = (*Store)(nil)
	_ app.PatchRecords     = (*Store)(nil)
	_ app.RecordStore      = (*Store)(nil)
	_ app.JoinStore        = (*Store)(nil)
)

// Deployments tells the database from every other one.
type Deployments interface {
	DeploymentID(ctx context.Context) (string, error)
}

// Store is the module's records.
type Store struct {
	db          *database.Handle
	deployments Deployments
	requests    *app.InstanceRequests
}

// New returns the records behind the module's handle of the database. A committed
// end of an instance cuts its requests among these.
func New(
	handle *database.Handle, deployments Deployments, requests *app.InstanceRequests,
) *Store {
	return &Store{db: handle, deployments: deployments, requests: requests}
}

//go:embed migrate
var migrations embed.FS

// Migrations are the module's set for [database.Collect].
func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate") // Only a bad name fails.

	return set
}

// InTx runs fn in one transaction, as [database.Handle.InTx] does. Once it has
// committed, it cuts the open requests of each instance that fn saved as ended.
func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	return errors.Join(s.requests.InTx(ctx, s.db.InTx, fn))
}

// scan reads the one row of a query into targets. It returns [sql.ErrNoRows]
// without one.
func (s *Store) scan(ctx context.Context, targets []any, query string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	err = querier.QueryRowContext(ctx, query, args...).Scan(targets...)
	if err != nil {
		return fmt.Errorf("read a row: %w", err)
	}

	return nil
}

// exec runs one statement that writes.
func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	_, err = querier.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}

	return nil
}

// writeOne runs a statement that returns the ID of the row that it writes, and
// fails with none if there's no row.
func (s *Store) writeOne(ctx context.Context, none error, query string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	return errors.Join(database.WriteOne(querier.QueryRowContext(ctx, query, args...), none))
}

// each calls read for every row of a query.
func (s *Store) each(
	ctx context.Context, read func(*sql.Rows) error, query string, args ...any,
) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	rows, err := querier.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("list rows: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	for rows.Next() {
		err = read(rows)
		if err != nil {
			return err
		}
	}

	return errors.Join(rows.Err())
}
