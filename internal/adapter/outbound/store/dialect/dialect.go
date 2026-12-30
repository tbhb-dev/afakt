// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dialect has what differs between the store's two databases, for the
// packages that write SQL for both.
package dialect

import (
	"database/sql"
	"errors"
	"fmt"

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
