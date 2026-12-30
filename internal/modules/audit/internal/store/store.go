// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the audit log in the server's database, SQLite or PostgreSQL.
package store

import (
	"embed"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/platform/database"
)

//go:embed migrate
var files embed.FS

// Migrations returns the files that make the module's tables, as [database.Collect]
// takes them.
func Migrations() fs.FS {
	set, _ := fs.Sub(files, "migrate") // It fails only for a path that isn't valid.

	return set
}

// Store keeps audit records.
type Store struct{ db *database.Handle }

var (
	_ audit.Writer = Store{db: nil}
	_ audit.Reader = Store{db: nil}
)

// New returns a store on the module's handle of the database.
func New(db *database.Handle) Store { return Store{db: db} }
