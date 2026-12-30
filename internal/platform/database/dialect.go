// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// ID is a public ID in the form that the database keeps.
func (h *Handle) ID(prefix, identifier string) (string, error) {
	if h.db.driver.Postgres {
		return typeid.UUID(prefix, identifier)
	}

	return typeid.Parse(prefix, identifier)
}

// PublicID is the public form of an ID that the database keeps.
func (h *Handle) PublicID(prefix, identifier string) (string, error) {
	if h.db.driver.Postgres {
		return typeid.FromUUID(prefix, identifier)
	}

	return typeid.Parse(prefix, identifier)
}

// OptionalID is ID for an ID that a row can leave empty.
func (h *Handle) OptionalID(prefix, identifier string) (sql.NullString, error) {
	if identifier == "" {
		return Optional(""), nil
	}

	key, err := h.ID(prefix, identifier)

	return Optional(key), err
}

// Optional stores an empty string as NULL.
func Optional(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

// Postgres says that the database is PostgreSQL, and not SQLite, for what a method here
// can't hide.
func (h *Handle) Postgres() bool { return h.db.driver.Postgres }

// Now is the database's clock, as SQL.
func (h *Handle) Now() string {
	if h.db.driver.Postgres {
		return "now()"
	}

	return "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')"
}

const timeLayout = "2006-01-02T15:04:05.000000Z"

// TimeValue gives SQLite, which stores times as text, the form of its defaults.
func (h *Handle) TimeValue(instant time.Time) any {
	switch {
	case instant.IsZero():
		return nil
	case h.db.driver.Postgres:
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
func (h *Handle) ForUpdate() string {
	if h.db.driver.Postgres {
		return " FOR UPDATE"
	}

	return ""
}

// UniqueViolation says whether err is a repeated key, and returns the name of
// the constraint. SQLite doesn't name it.
func (h *Handle) UniqueViolation(err error) (string, bool) { return h.db.driver.Repeated(err) }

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
