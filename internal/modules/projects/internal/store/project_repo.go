// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/projects/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
)

const columns = "id, name, revision, created_at, updated_at"

// CreateProject stores a new project at revision one, with its history and event.
func (s *Store) CreateProject(
	ctx context.Context, name string, actor history.Actor,
) (projects.Project, error) {
	record, err := domain.New(name, time.Now(), idbytes.New())
	if err != nil {
		return projects.Project{}, fmt.Errorf("new project: %w", err)
	}

	err = s.db.InTx(ctx, func(ctx context.Context) error {
		added, err := s.insert(ctx, record)

		switch {
		case err != nil:
			return err
		case !added:
			return projects.ErrNameTaken
		default:
			return s.record(ctx, record, actor)
		}
	})
	if err != nil {
		return projects.Project{}, fmt.Errorf("create project: %w", err)
	}

	return record, nil
}

// EnsureDefaultProject adds the default project, with its history and event, to a database
// that doesn't have it, and does nothing to one that does. The server calls it at its
// start, after the migrations.
func (s *Store) EnsureDefaultProject(ctx context.Context) error {
	record := domain.Default(time.Now())

	err := s.db.InTx(ctx, func(ctx context.Context) error {
		added, err := s.insert(ctx, record)

		switch {
		case err != nil:
			return err
		case added:
			return s.record(ctx, record, history.Actor{Kind: history.Server, ID: ""})
		}

		// The row that was in the way has to be the default project, by its ID.
		_, err = s.read(ctx, projects.DefaultID, "")
		if errors.Is(err, projects.ErrNotFound) {
			return fmt.Errorf("another project has its name: %w", projects.ErrNameTaken)
		}

		return err
	})
	if err != nil {
		return fmt.Errorf("add the default project: %w", err)
	}

	return nil
}

// insert adds a project's row in the open transaction. It says whether it did, which it
// doesn't for a repeated name or ID.
func (s *Store) insert(ctx context.Context, record projects.Project) (bool, error) {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return false, fmt.Errorf("reach the database: %w", err)
	}

	key, err := s.db.ID(history.Project.IDPrefix(), record.ID)
	if err != nil {
		return false, fmt.Errorf("prepare project: %w", err)
	}

	const query = `INSERT INTO projects (id, name, revision, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING id`

	err = transaction.QueryRowContext(ctx, query, key, record.Name, record.Revision,
		s.db.TimeValue(record.CreatedAt), s.db.TimeValue(record.UpdatedAt)).Scan(&key)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("insert project: %w", err)
	default:
		return true, nil
	}
}

// ReadProject reads the project with this name or ID.
func (s *Store) ReadProject(ctx context.Context, ref string) (projects.Project, error) {
	return s.read(ctx, ref, "")
}

// read reads the project that ref names, and ends the query with lock. Only a reference
// with the whole prefix is an ID, and no name can have it.
func (s *Store) read(ctx context.Context, ref, lock string) (projects.Project, error) {
	column, value := "name", ref

	if strings.HasPrefix(ref, history.Project.IDPrefix()+"_") {
		key, err := s.db.ID(history.Project.IDPrefix(), ref)
		if err != nil {
			return projects.Project{}, projects.ErrNotFound
		}

		column, value = "id", key
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return projects.Project{}, fmt.Errorf("reach the database: %w", err)
	}

	const query = "SELECT " + columns + " FROM projects WHERE "

	return s.scan(querier.QueryRowContext(ctx, query+column+"=$1"+lock, value))
}

// ListProjects returns the projects, sorted by the bytes of their names.
func (s *Store) ListProjects(ctx context.Context) ([]projects.Project, error) {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	rows, err := querier.QueryContext(ctx, "SELECT "+columns+" FROM projects ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []projects.Project

	for rows.Next() {
		record, err := s.scan(rows)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	return records, nil
}

// RenameProject gives the project with this name or ID another name, with its history and
// event. It changes nothing of a project that has the name already.
func (s *Store) RenameProject(
	ctx context.Context, ref, name string, actor history.Actor,
) (projects.Project, error) {
	var renamed projects.Project

	err := s.db.InTx(ctx, func(ctx context.Context) error {
		current, err := s.read(ctx, ref, s.db.ForUpdate())
		if err != nil {
			return err
		}

		renamed, err = domain.Rename(current, name, time.Now())
		if err != nil || renamed == current {
			return err
		}

		err = s.update(ctx, renamed)
		if err != nil {
			return err
		}

		return s.record(ctx, renamed, actor)
	})
	if err != nil {
		return projects.Project{}, fmt.Errorf("rename project: %w", err)
	}

	return renamed, nil
}

// update writes a renamed project's row in the open transaction.
func (s *Store) update(ctx context.Context, record projects.Project) error {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	key, err := s.db.ID(history.Project.IDPrefix(), record.ID)
	if err != nil {
		return fmt.Errorf("prepare project: %w", err)
	}

	const query = "UPDATE projects SET name=$1, revision=$2, updated_at=$3 WHERE id=$4"

	_, err = transaction.ExecContext(ctx, query, record.Name, record.Revision,
		s.db.TimeValue(record.UpdatedAt), key)
	// The name is the only unique value that changes.
	if _, taken := s.db.UniqueViolation(err); taken {
		return projects.ErrNameTaken
	}

	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	return nil
}

func (s *Store) scan(row interface{ Scan(dest ...any) error }) (projects.Project, error) {
	var (
		record           projects.Project
		key              string
		created, updated database.Time
	)

	err := row.Scan(&key, &record.Name, &record.Revision, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return projects.Project{}, projects.ErrNotFound
	}

	if err != nil {
		return projects.Project{}, fmt.Errorf("read project: %w", err)
	}

	record.ID, err = s.db.PublicID(history.Project.IDPrefix(), key)
	if err != nil {
		return projects.Project{}, fmt.Errorf("read project: %w", err)
	}

	record.CreatedAt, record.UpdatedAt = created.Time, updated.Time

	return record, nil
}
