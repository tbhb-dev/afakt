// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Lock order: the start, then its stream, then the content. A transaction that
// takes several of these rows takes them in this order.

// contentPage is how many records one read of the sweep returns.
const contentPage = 100

// unreferenced holds for content that no row refers to.
const unreferenced = `NOT EXISTS (SELECT 1 FROM workload_starts
	WHERE workload_starts.input_content_id=workload_content.id)
	AND NOT EXISTS (SELECT 1 FROM workload_output_parts
	WHERE workload_output_parts.content_id=workload_content.id)`

// expired holds for content to delete. $1 is now, and $2 the latest time at which
// unreferenced content became available.
const expired = `((state='writing' AND write_until<=$1)
	OR (state='available' AND available_at<=$2 AND ` + unreferenced + `))`

// DeploymentID tells the database from every other one.
func (s *Store) DeploymentID(ctx context.Context) (string, error) {
	identifier, err := s.deployments.DeploymentID(ctx)
	if err != nil {
		return "", fmt.Errorf("read deployment ID: %w", err)
	}

	return identifier, nil
}

// BeginContent records content that's about to be written.
func (s *Store) BeginContent(ctx context.Context, content workloads.Content) error {
	const insert = `INSERT INTO workload_content (id, project_id, object_name, kind, start_id,
		stream, size, digest, state, created_at, write_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'writing', $9, $10)`

	key, keyErr := s.db.ID("workload_content", content.ID)
	project, projectErr := s.db.ID("project", content.ProjectID)

	var (
		start, stream any
		startErr      error
	)

	if content.Kind == workloads.OutputContent {
		start, startErr = s.db.ID("workload_start", content.StartID)
		stream = string(content.Stream)
	}

	err := errors.Join(keyErr, projectErr, startErr)
	if err != nil {
		return err
	}

	err = s.exec(ctx, insert, key, project, content.ObjectName,
		string(content.Kind), start, stream, content.Size, content.Digest,
		s.db.TimeValue(content.CreatedAt), s.db.TimeValue(content.WriteUntil))
	if err != nil {
		return fmt.Errorf("record content: %w", err)
	}

	return nil
}

// CompleteContent makes written content available. A writer that's too late, or
// whose content the sweep has marked, gets [workloads.ErrContentNotAvailable].
func (s *Store) CompleteContent(ctx context.Context, id, nuid string, now time.Time) error {
	key, err := s.db.ID("workload_content", id)
	if err != nil {
		return err
	}

	const update = `UPDATE workload_content SET state='available', object_nuid=$1, available_at=$2
		WHERE id=$3 AND state='writing' AND write_until>$2 RETURNING id`

	return s.writeOne(ctx, workloads.ErrContentNotAvailable, update, nuid, s.db.TimeValue(now), key)
}

// DiscardContent marks content whose write failed, for the next sweep to delete.
// It leaves content that did become available alone.
func (s *Store) DiscardContent(ctx context.Context, id string, now time.Time) error {
	key, err := s.db.ID("workload_content", id)
	if err != nil {
		return err
	}

	const update = `UPDATE workload_content SET state='deleting', deleting_at=$1
		WHERE id=$2 AND state='writing'`

	err = s.exec(ctx, update, s.db.TimeValue(now), key)
	if err != nil {
		return fmt.Errorf("discard content: %w", err)
	}

	return nil
}

// ReferInput makes available input the one of a start. Content that's being
// written or deleted can't be referred to, and a start keeps its first input.
func (s *Store) ReferInput(ctx context.Context, projectID, startID, contentID string) error {
	project, projectErr := s.db.ID("project", projectID)
	start, startErr := s.db.ID("workload_start", startID)
	content, contentErr := s.db.ID("workload_content", contentID)

	err := errors.Join(projectErr, startErr, contentErr)
	if err != nil {
		return err
	}

	return s.InTx(ctx, func(ctx context.Context) error {
		lockStart := "SELECT id FROM workload_starts WHERE id=$1 AND project_id=$2" + s.db.ForUpdate()

		err := s.writeOne(ctx, workloads.ErrWorkloadNotFound, lockStart, start, project)
		if err != nil {
			return err
		}

		lock := `SELECT id FROM workload_content WHERE id=$1 AND project_id=$2 AND kind='input'
			AND state='available'` + s.db.ForUpdate()

		err = s.writeOne(ctx, workloads.ErrContentNotAvailable, lock, content, project)
		if err != nil {
			return err
		}

		const refer = `UPDATE workload_starts SET input_content_id=$1
			WHERE id=$2 AND (input_content_id IS NULL OR input_content_id=$1) RETURNING id`

		return s.writeOne(ctx, workloads.ErrContentNotAvailable, refer, content, start)
	})
}

// ExpiredContent returns a page of content that's ready to be marked for
// deletion, after the ID of the last page. The first page comes after "".
func (s *Store) ExpiredContent(
	ctx context.Context, now, unreferencedBefore time.Time, after string,
) ([]string, error) {
	const query = `SELECT id FROM workload_content WHERE id>$3 AND ` + expired + `
		ORDER BY id LIMIT $4`

	cursor, err := s.cursor(after)
	if err != nil {
		return nil, err
	}

	var ids []string

	err = s.each(ctx, func(rows *sql.Rows) error {
		var key string

		err := rows.Scan(&key)
		if err != nil {
			return fmt.Errorf("read expired content: %w", err)
		}

		identifier, err := s.db.PublicID("workload_content", key)
		ids = append(ids, identifier)

		return errors.Join(err)
	}, query, s.db.TimeValue(now), s.db.TimeValue(unreferencedBefore), cursor, contentPage)
	if err != nil {
		return nil, fmt.Errorf("list expired content: %w", err)
	}

	return ids, nil
}

// cursor spells the ID after which a page starts.
func (s *Store) cursor(after string) (string, error) {
	switch {
	case after != "":
		return s.db.ID("workload_content", after)
	// Only PostgreSQL locks rows, and it can't compare an ID with "".
	case s.db.ForUpdate() != "":
		return "00000000-0000-0000-0000-000000000000", nil
	default:
		return "", nil
	}
}

// MarkContent marks one piece of content for deletion, if it's still expired
// once the transaction holds its row. Otherwise it changes nothing.
func (s *Store) MarkContent(
	ctx context.Context, id string, now, unreferencedBefore time.Time,
) error {
	key, err := s.db.ID("workload_content", id)
	if err != nil {
		return err
	}

	return s.InTx(ctx, func(ctx context.Context) error {
		// A reference holds this lock. The update after it then sees the reference.
		lock := "SELECT id FROM workload_content WHERE id=$1" + s.db.ForUpdate()

		err := s.writeOne(ctx, workloads.ErrWorkloadNotFound, lock, key)
		if errors.Is(err, workloads.ErrWorkloadNotFound) {
			return nil
		}

		if err != nil {
			return err
		}

		const mark = `UPDATE workload_content SET state='deleting', deleting_at=$1
			WHERE id=$3 AND ` + expired

		err = s.exec(ctx, mark,
			s.db.TimeValue(now), s.db.TimeValue(unreferencedBefore), key)
		if err != nil {
			return fmt.Errorf("mark content: %w", err)
		}

		return nil
	})
}

// DeletingContent returns a page of the content that's marked for deletion, with
// its ID and object.
func (s *Store) DeletingContent(ctx context.Context, after string) ([]workloads.Content, error) {
	const query = `SELECT id, object_name, object_nuid FROM workload_content
		WHERE state='deleting' AND id>$1 ORDER BY id LIMIT $2`

	cursor, err := s.cursor(after)
	if err != nil {
		return nil, err
	}

	var page []workloads.Content

	err = s.each(ctx, func(rows *sql.Rows) error {
		var (
			content workloads.Content
			key     string
			nuid    sql.NullString
		)

		err := rows.Scan(&key, &content.ObjectName, &nuid)
		if err != nil {
			return fmt.Errorf("read deleting content: %w", err)
		}

		content.ID, err = s.db.PublicID("workload_content", key)
		content.ObjectNUID = nuid.String
		page = append(page, content)

		return errors.Join(err)
	}, query, cursor, contentPage)
	if err != nil {
		return nil, fmt.Errorf("list deleting content: %w", err)
	}

	return page, nil
}

// RemoveContent deletes the record of content whose object is gone. A record
// that a row refers to stays, because the database refuses its deletion.
func (s *Store) RemoveContent(ctx context.Context, id string) error {
	key, err := s.db.ID("workload_content", id)
	if err != nil {
		return err
	}

	const remove = "DELETE FROM workload_content WHERE id=$1 AND state='deleting'"

	err = s.exec(ctx, remove, key)
	if err != nil {
		return fmt.Errorf("delete content record: %w", err)
	}

	return nil
}

// HasContent says whether a record names this object, by its name or its NUID.
func (s *Store) HasContent(ctx context.Context, objectName, nuid string) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM workload_content
		WHERE object_name=$1 OR object_nuid=$2)`

	var found bool

	err := s.scan(ctx, []any{&found}, query, objectName, nuid)
	if err != nil {
		return false, fmt.Errorf("look for content: %w", err)
	}

	return found, nil
}
