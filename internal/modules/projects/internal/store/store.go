// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the projects in the server's database, SQLite or PostgreSQL. Each
// new or changed project commits with its history and its event.
package store

import (
	"context"
	"embed"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// Store is the module's records.
type Store struct{ db *database.Handle }

// New returns the records behind the module's handle of the database.
func New(handle *database.Handle) *Store { return &Store{db: handle} }

//go:embed migrate
var migrations embed.FS

// Migrations are the module's set for [database.Collect].
func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate") // Sub refuses only a malformed name.

	return set
}

// record writes the history and the event of a project's latest revision, in the
// transaction that made it.
func (s *Store) record(
	ctx context.Context, project projects.Project, actor history.Actor,
) error {
	var change history.Change

	change.Kind, change.RecordID, change.ProjectID = history.Project, project.ID, project.ID
	change.Revision, change.Actor, change.HappenedAt = project.Revision, actor, project.UpdatedAt
	change.Fields = []history.Field{{Name: "name", Value: project.Name}}

	return events.RecordChange(ctx, s.db, change)
}
