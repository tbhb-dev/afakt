// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the audit log in the server's database, SQLite or PostgreSQL.
// Entries only get added.
package store

import (
	"embed"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var (
	_ audit.Writer = (*Store)(nil)
	_ audit.Reader = (*Store)(nil)
)

// Store is the log.
type Store struct{ db *database.Handle }

// New returns the log behind the module's handle of the database.
func New(handle *database.Handle) *Store { return &Store{db: handle} }

//go:embed migrate
var migrations embed.FS

// Migrations are the module's set for [database.Collect].
func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate") // Sub refuses only a malformed name.

	return set
}
