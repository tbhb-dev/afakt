// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps agent launches in the server's database, SQLite or PostgreSQL.
package store

import (
	"embed"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var _ app.Store = Store{db: nil}

// Store has the module's table.
type Store struct{ db *database.Handle }

// New returns the store behind the module's handle of the database.
func New(handle *database.Handle) Store { return Store{db: handle} }

//go:embed migrate
var migrations embed.FS

// Migrations are the module's set for [database.Collect].
func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate") // Sub refuses only a malformed name.

	return set
}
