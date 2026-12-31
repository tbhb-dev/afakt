// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dialect has what differs between the store's two databases, for the
// packages that write SQL for both.
package dialect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// Database is a pool of one of the two databases.
type Database struct {
	DB       *sql.DB
	Postgres bool
}

// ID is a public ID in the form that the database keeps.
func (d Database) ID(prefix, identifier string) (string, error) {
	if d.Postgres {
		return typeid.UUID(prefix, identifier)
	}

	return typeid.Parse(prefix, identifier)
}

// PublicID is the public form of an ID that the database keeps.
func (d Database) PublicID(prefix, identifier string) (string, error) {
	if d.Postgres {
		return typeid.FromUUID(prefix, identifier)
	}

	return typeid.Parse(prefix, identifier)
}

// OptionalID is ID for an ID that a row can leave empty.
func (d Database) OptionalID(prefix, identifier string) (sql.NullString, error) {
	if identifier == "" {
		return Optional(""), nil
	}

	key, err := d.ID(prefix, identifier)

	return Optional(key), err
}

// Optional stores an empty string as NULL.
func Optional(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

// Now is the database's clock, as SQL.
func (d Database) Now() string {
	if d.Postgres {
		return "now()"
	}

	return "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')"
}

const timeLayout = "2006-01-02T15:04:05.000000Z"

// TimeValue gives SQLite, which stores times as text, the form of its defaults.
func (d Database) TimeValue(instant time.Time) any {
	switch {
	case instant.IsZero():
		return nil
	case d.Postgres:
		return instant
	default:
		return instant.UTC().Format(timeLayout)
	}
}

// Time reads a time from either database. NULL reads as the zero time.
type Time struct{ time.Time }

var errTimeColumn = errors.New("unexpected time column")

// Scan implements sql.Scanner.
func (t *Time) Scan(value any) error {
	var err error

	switch value := value.(type) {
	case nil:
		t.Time = time.Time{}
	case time.Time:
		t.Time = value.UTC()
	case string:
		t.Time, err = time.Parse(timeLayout, value)
	default:
		err = fmt.Errorf("%w: %T", errTimeColumn, value)
	}

	return err
}

// ForUpdate locks the rows that a transaction reads. SQLite's transactions take
// the database's only write lock at their beginning.
func (d Database) ForUpdate() string {
	if d.Postgres {
		return " FOR UPDATE"
	}

	return ""
}

// Transaction runs work, and commits if it returns no error. On PostgreSQL it
// has READ COMMITTED, whatever the database's default is. A stricter level
// would fail a taken name with an error of its own. SQLite's driver ignores the
// level.
func (d Database) Transaction(ctx context.Context, work func(*sql.Tx) error) error {
	options := &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: false}

	transaction, err := d.DB.BeginTx(ctx, options)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	err = work(transaction)
	if err != nil {
		return err
	}

	err = transaction.Commit()
	if err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// WriteOne reads the ID that a write returns, and fails with none without one.
func WriteOne(row *sql.Row, none error) error {
	var key string

	err := row.Scan(&key)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none
	case err != nil:
		return fmt.Errorf("write record: %w", err)
	default:
		return nil
	}
}
