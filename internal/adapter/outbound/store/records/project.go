// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/project"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const projectColumns = "id, name, revision, created_at, updated_at"

// InsertProject stores a new project at revision one, with its history and event.
func (s Store) InsertProject(
	ctx context.Context,
	name string,
	actor history.Actor,
) (project.Project, error) {
	record, err := project.New(name, time.Now(), idbytes.New())
	if err != nil {
		return project.Project{}, fmt.Errorf("new project: %w", err)
	}

	key, err := s.database.ID(history.Project.IDPrefix(), record.ID)
	if err != nil {
		return project.Project{}, fmt.Errorf("prepare project: %w", err)
	}

	err = s.readCommitted(ctx, func(transaction *sql.Tx) error {
		const query = `INSERT INTO projects (id, name, revision, created_at, updated_at)
			VALUES ($1,$2,1,$3,$4) ON CONFLICT (name) DO NOTHING RETURNING id`

		row := transaction.QueryRowContext(ctx, query, key, record.Name,
			s.timeValue(record.CreatedAt), s.timeValue(record.UpdatedAt))

		err := dialect.WriteOne(row, project.ErrNameTaken)
		if err != nil {
			return err
		}

		var change history.Change

		change.Kind, change.RecordID, change.ProjectID = history.Project, record.ID, record.ID
		change.Revision, change.Actor, change.HappenedAt = 1, actor, record.CreatedAt
		change.Fields = []history.Field{{Name: "name", Value: record.Name}}

		return s.recordChange(ctx, transaction, change)
	})
	if err != nil {
		return project.Project{}, err
	}

	return record, nil
}

// ReadProject reads the project with this name or ID. Only a reference with the
// whole prefix is an ID, and no name can have it.
func (s Store) ReadProject(ctx context.Context, ref string) (project.Project, error) {
	query := "SELECT " + projectColumns + " FROM projects WHERE name=$1"
	value := ref

	if strings.HasPrefix(ref, history.Project.IDPrefix()+"_") {
		key, err := s.database.ID(history.Project.IDPrefix(), ref)
		if err != nil {
			return project.Project{}, project.ErrNotFound
		}

		query, value = "SELECT "+projectColumns+" FROM projects WHERE id=$1", key
	}

	return s.scanProject(s.database.DB.QueryRowContext(ctx, query, value))
}

// ListProjects returns the projects, sorted by the bytes of their names.
func (s Store) ListProjects(ctx context.Context) ([]project.Project, error) {
	// Without a collation, PostgreSQL sorts by the database's language.
	query := "SELECT " + projectColumns + " FROM projects ORDER BY name COLLATE BINARY"
	if s.database.Postgres {
		query = "SELECT " + projectColumns + ` FROM projects ORDER BY name COLLATE "C"`
	}

	rows, err := s.database.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []project.Project

	for rows.Next() {
		record, err := s.scanProject(rows)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	return records, errors.Join(rows.Err())
}

func (s Store) scanProject(row interface{ Scan(dest ...any) error }) (project.Project, error) {
	var (
		record           project.Project
		key              string
		created, updated storedTime
	)

	err := row.Scan(&key, &record.Name, &record.Revision, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return record, project.ErrNotFound
	}

	if err != nil {
		return record, fmt.Errorf("read project: %w", err)
	}

	record.ID, err = s.database.PublicID(history.Project.IDPrefix(), key)
	record.CreatedAt, record.UpdatedAt = created.Time, updated.Time

	return record, errors.Join(err)
}

// readCommitted is transaction with READ COMMITTED on PostgreSQL, whatever the
// database's default is. A stricter level would fail a taken name with an error
// of its own.
func (s connection) readCommitted(ctx context.Context, work func(*sql.Tx) error) error {
	var options *sql.TxOptions

	if s.database.Postgres {
		options = &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: false}
	}

	return s.transactionWith(ctx, options, work)
}
