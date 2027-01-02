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
	"go.tbhb.dev/afakt/internal/platform/database"
)

// Lock order: the instance, then its stream, then the content. A transaction that
// takes several of these rows takes them in this order.

// contentPage is how many records one read of the sweep returns.
const contentPage = 100

// unreferenced holds for content that no output part or patch refers to, and no
// workload that hasn't ended.
const unreferenced = `NOT EXISTS (SELECT 1 FROM workload_output_parts
	WHERE workload_output_parts.content_id=workload_content.id)
	AND NOT EXISTS (SELECT 1 FROM workload_patches
	WHERE workload_patches.content_id=workload_content.id)
	AND NOT EXISTS (SELECT 1 FROM workloads
	WHERE workloads.stdin_workload_content_id=workload_content.id AND workloads.ended_at IS NULL)`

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
	const insert = `INSERT INTO workload_content (id, project_id, object_name, instance_id,
		stream, size, digest, state, created_at, write_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'writing', $8, $9)`

	key, keyErr := s.db.ID("workload_content", content.ID)
	project, projectErr := s.db.ID("project", content.ProjectID)

	instance, instanceErr := s.db.OptionalID("workload_instance", content.InstanceID)

	err := errors.Join(keyErr, projectErr, instanceErr)
	if err != nil {
		return err
	}

	err = s.exec(ctx, insert, key, project, content.ObjectName,
		instance, database.Optional(string(content.Stream)), content.Size, content.Digest,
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

// StoredInput returns the record of an available input. It fails with
// [workloads.ErrContentDamaged] without one.
func (s *Store) StoredInput(ctx context.Context, contentID string) (workloads.Content, error) {
	const query = `SELECT object_name, object_nuid, size, digest FROM workload_content
		WHERE id=$1 AND state='available' AND instance_id IS NULL`

	var content workloads.Content

	key, err := s.db.ID("workload_content", contentID)
	if err != nil {
		return content, err
	}

	err = s.scan(ctx, []any{
		&content.ObjectName, &content.ObjectNUID, &content.Size, &content.Digest,
	}, query, key)
	if errors.Is(err, sql.ErrNoRows) {
		return content, workloads.ErrContentDamaged
	}

	if err != nil {
		return content, fmt.Errorf("read the input's record: %w", err)
	}

	content.ID = contentID

	return content, nil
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

		// An ended workload lets go of its input, so that the record can go.
		const release = `UPDATE workloads SET stdin_workload_content_id=NULL
			WHERE stdin_workload_content_id=$1 AND ended_at IS NOT NULL
			AND EXISTS (SELECT 1 FROM workload_content WHERE id=$1 AND state='deleting')`

		err = s.exec(ctx, release, key)
		if err != nil {
			return fmt.Errorf("release content: %w", err)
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
