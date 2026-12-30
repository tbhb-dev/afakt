// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the records of secrets and their encrypted values in the server's
// database, SQLite or PostgreSQL.
package store

import (
	"embed"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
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

// Store keeps secrets.
type Store struct{ db *database.Handle }

var _ app.Records = Store{db: nil}

// New returns a store on the module's handle of the database.
func New(db *database.Handle) Store { return Store{db: db} }
