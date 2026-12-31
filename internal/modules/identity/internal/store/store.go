// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the authority's certificate, the public halves of the token keys and
// the list of issued certificates in the server's database, SQLite or PostgreSQL. It never
// gets a private key.
package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var _ app.Records = (*Store)(nil)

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
