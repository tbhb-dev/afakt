// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the authority's certificate, the public halves of the token keys, the
// list of issued certificates, and the sign-in tokens and sign-ins of af in the server's
// database, SQLite or PostgreSQL. It never gets a private key or a signed token.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var (
	_ app.Records   = (*Store)(nil)
	_ app.AFRecords = (*Store)(nil)
)

// Store is the module's records.
type Store struct{ db *database.Handle }

// New returns the records behind the module's handle of the database.
func New(handle *database.Handle) *Store { return &Store{db: handle} }

//go:embed migrate
var migrations embed.FS

// Migrations are the module's set for [database.Collect].
func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate") // Only a bad name fails.

	return set
}

// InTx runs work in one transaction, as [database.Handle.InTx] does.
func (s *Store) InTx(ctx context.Context, work func(context.Context) error) error {
	err := s.db.InTx(ctx, work)
	if err != nil {
		return fmt.Errorf("in a transaction: %w", err)
	}

	return nil
}

// newID makes the ID of a new row of that time, in the form that the database keeps.
func (s *Store) newID(prefix string, now time.Time) (string, error) {
	key, err := s.db.ID(prefix, typeid.New(prefix, now, idbytes.New()))
	if err != nil {
		return "", fmt.Errorf("make %s ID: %w", prefix, err)
	}

	return key, nil
}

func (s *Store) exec(ctx context.Context, query string, args ...any) (int64, error) {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return 0, fmt.Errorf("reach the database: %w", err)
	}

	result, err := querier.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("write: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count written rows: %w", err)
	}

	return rows, nil
}

// one gives read the row of a query, or fails with none without a row.
func (s *Store) one(
	ctx context.Context, none error, read func(scan func(...any) error) error,
	query string, args ...any,
) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	err = read(querier.QueryRowContext(ctx, query, args...).Scan)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none
	case err != nil:
		return fmt.Errorf("read a row: %w", err)
	default:
		return nil
	}
}

// list returns every row of a query.
func list[T any](
	ctx context.Context, s *Store, scan func(func(...any) error) (T, error),
	query string, args ...any,
) ([]T, error) {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("reach the database: %w", err)
	}

	rows, err := querier.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list rows: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var found []T

	for rows.Next() {
		row, err := scan(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("read a row: %w", err)
		}

		found = append(found, row)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("go through the rows: %w", err)
	}

	return found, nil
}
