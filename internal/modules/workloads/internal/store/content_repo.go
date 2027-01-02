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
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// Lock order: the instance, then its stream, then the content. A transaction that
// takes several of these rows takes them in this order.

// contentPage is how many records one read of the sweep returns.
const contentPage = 100

// maxHoldOwner is the longest owner name that workload_content_holds allows.
const maxHoldOwner = 255

// unheld holds for content that no row in workload_content_holds keeps.
const unheld = `NOT EXISTS (SELECT 1 FROM workload_content_holds
	WHERE workload_content_holds.content_id=workload_content.id)`

// expired holds for content to delete. $1 is now, and $2 the latest time at which
// unheld content became available.
const expired = `((state='writing' AND write_until<=$1)
	OR (state='available' AND available_at<=$2 AND ` + unheld + `))`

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
	ctx context.Context, now, unheldBefore time.Time, after string,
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
	}, query, s.db.TimeValue(now), s.db.TimeValue(unheldBefore), cursor, contentPage)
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
	ctx context.Context, id string, now, unheldBefore time.Time,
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
			s.db.TimeValue(now), s.db.TimeValue(unheldBefore), key)
		if err != nil {
			return fmt.Errorf("mark content: %w", err)
		}

		return nil
	})
}

// HoldContent keeps available content of projectID from the sweep on behalf of
// owner. It fails with [workloads.ErrContentNotAvailable] if the content isn't
// available anymore.
func (s *Store) HoldContent(ctx context.Context, projectID, contentID, owner string) error {
	if !validHoldOwner(owner) {
		return workloads.ErrInvalidContentHold
	}

	project, err := s.db.ID("project", projectID)
	if err != nil {
		return err
	}

	key, err := s.db.ID("workload_content", contentID)
	if err != nil {
		return workloads.ErrContentNotAvailable
	}

	return s.InTx(ctx, func(ctx context.Context) error {
		lock := `SELECT id FROM workload_content
			WHERE id=$1 AND project_id=$2 AND state='available'` + s.db.ForUpdate()

		err := s.writeOne(ctx, workloads.ErrContentNotAvailable, lock, key, project)
		if err != nil {
			return err
		}

		return s.addHold(ctx, key, owner)
	})
}

// ReleaseContent drops owner's hold on contentID in projectID. It does nothing
// if owner doesn't hold it.
func (s *Store) ReleaseContent(ctx context.Context, projectID, contentID, owner string) error {
	if !validHoldOwner(owner) {
		return workloads.ErrInvalidContentHold
	}

	project, projectErr := s.db.ID("project", projectID)
	key, keyErr := s.db.ID("workload_content", contentID)

	err := errors.Join(projectErr, keyErr)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `DELETE FROM workload_content_holds
		WHERE content_id=$1 AND owner=$2
		AND EXISTS (SELECT 1 FROM workload_content WHERE id=$1 AND project_id=$3)`,
		key, owner, project)
	if err != nil {
		return fmt.Errorf("release content hold: %w", err)
	}

	return nil
}

func (s *Store) addHold(ctx context.Context, contentKey, owner string) error {
	err := s.exec(ctx, `INSERT INTO workload_content_holds (content_id, owner)
		VALUES ($1, $2) ON CONFLICT (content_id, owner) DO NOTHING`, contentKey, owner)
	if err != nil {
		return fmt.Errorf("hold content: %w", err)
	}

	return nil
}

func validHoldOwner(owner string) bool {
	return owner != "" && len(owner) <= maxHoldOwner &&
		utf8.ValidString(owner) && !strings.ContainsRune(owner, 0)
}

func inputHoldOwner(workloadKey string) string { return "workload:" + workloadKey }

func outputPartHoldOwner(instanceKey string, stream workloads.Stream, offset int64) string {
	return fmt.Sprintf("output-part:%s:%s:%d", instanceKey, stream, offset)
}

func patchHoldOwner(instanceKey string) string { return "patch:" + instanceKey }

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
