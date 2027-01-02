// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the records of the module forge in the server's database,
// SQLite or PostgreSQL. Each new or changed record commits with its history and
// its event.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var (
	_ app.ProviderStore   = (*Store)(nil)
	_ app.ConnectionStore = (*Store)(nil)
	_ app.RepositoryStore = (*Store)(nil)
)

// The history's name for the forge's ID of a record.
const fieldExternalID = "externalID"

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
	return errors.Join(s.db.InTx(ctx, work))
}

// newID makes the ID of a new record, and returns also the form that the
// database keeps.
func (s *Store) newID(kind history.Kind, attribution app.Attribution) (string, string, error) {
	identifier := typeid.New(kind.IDPrefix(), attribution.At, idbytes.New())

	key, err := s.db.ID(kind.IDPrefix(), identifier)
	if err != nil {
		return "", "", fmt.Errorf("make %s ID: %w", kind, err)
	}

	return identifier, key, nil
}

// publicID turns an ID that the database keeps into the public one, in place.
func (s *Store) publicID(kind history.Kind, value *string) error {
	identifier, err := s.db.PublicID(kind.IDPrefix(), *value)
	if err != nil {
		return fmt.Errorf("read %s ID: %w", kind, err)
	}

	*value = identifier

	return nil
}

// record writes the history and the event of a change, in the transaction that
// made it.
func (s *Store) record(
	ctx context.Context,
	change history.Change,
	attribution app.Attribution,
) error {
	change.HappenedAt, change.Actor = attribution.At, attribution.Actor

	err := events.RecordChange(ctx, s.db, change)
	if err != nil {
		return fmt.Errorf("record %s: %w", change.Kind, err)
	}

	return nil
}

// revision is a change to fill in with the time and the actor.
func revision(
	kind history.Kind, recordID, projectID string, number uint64, fields ...history.Field,
) history.Change {
	var change history.Change

	change.Kind, change.RecordID, change.ProjectID = kind, recordID, projectID
	change.Revision, change.Fields = number, fields

	return change
}

// inserted runs an insert that does nothing on a repeated key and returns the ID
// of a new row. It says whether there's one.
func inserted(
	ctx context.Context, transaction database.Querier, query string, args ...any,
) (bool, error) {
	var key string

	err := transaction.QueryRowContext(ctx, query, args...).Scan(&key)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("insert: %w", err)
	default:
		return true, nil
	}
}
