// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

// forUpdate locks the rows that a transaction reads. SQLite's transactions take
// the database's only write lock at their beginning.
func (s connection) forUpdate() string {
	if s.database.Postgres {
		return " FOR UPDATE"
	}

	return ""
}

// transaction runs work, and commits if it returns no error.
func (s connection) transaction(ctx context.Context, work func(*sql.Tx) error) error {
	return s.transactionWith(ctx, nil, work)
}

func (s connection) transactionWith(
	ctx context.Context, options *sql.TxOptions, work func(*sql.Tx) error,
) error {
	transaction, err := s.database.DB.BeginTx(ctx, options)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	err = work(transaction)
	if err != nil {
		return err
	}

	err = transaction.Commit()
	if err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// BeginContent records content that's about to be written.
func (s Store) BeginContent(ctx context.Context, content workload.Content) error {
	return s.transaction(ctx, func(transaction *sql.Tx) error {
		return s.insertContent(ctx, transaction, content)
	})
}

func (s Store) insertContent(
	ctx context.Context, transaction *sql.Tx, content workload.Content,
) error {
	const insert = `INSERT INTO workload_content (id, project_id, object_name, kind, start_id,
		stream, size, digest, state, created_at, write_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'writing', $9, $10)`

	key, keyErr := s.database.ID("workload_content", content.ID)
	project, projectErr := s.database.ID("project", content.ProjectID)

	var (
		start, stream any
		startErr      error
	)

	if content.Kind == workload.OutputContent {
		start, startErr = s.database.ID("workload_start", content.StartID)
		stream = string(content.Stream)
	}

	err := errors.Join(keyErr, projectErr, startErr)
	if err != nil {
		return err
	}

	_, err = transaction.ExecContext(ctx, insert, key, project, content.ObjectName,
		string(content.Kind), start, stream, content.Size, content.Digest,
		s.timeValue(content.CreatedAt), s.timeValue(content.WriteUntil))
	if err != nil {
		return fmt.Errorf("record content: %w", err)
	}

	return nil
}

// CompleteContent makes written content available. A writer that's too late, or
// whose content the sweep has marked, gets [workload.ErrContentNotAvailable].
func (s Store) CompleteContent(ctx context.Context, id, nuid string, now time.Time) error {
	key, err := s.database.ID("workload_content", id)
	if err != nil {
		return err
	}

	const update = `UPDATE workload_content SET state='available', object_nuid=$1, available_at=$2
		WHERE id=$3 AND state='writing' AND write_until>$2 RETURNING id`

	return dialect.WriteOne(s.database.DB.QueryRowContext(ctx, update, nuid, s.timeValue(now), key),
		workload.ErrContentNotAvailable)
}

// DiscardContent marks content whose write failed, for the next sweep to delete.
// It leaves content that did become available alone.
func (s Store) DiscardContent(ctx context.Context, id string, now time.Time) error {
	key, err := s.database.ID("workload_content", id)
	if err != nil {
		return err
	}

	const update = `UPDATE workload_content SET state='deleting', deleting_at=$1
		WHERE id=$2 AND state='writing'`

	_, err = s.database.DB.ExecContext(ctx, update, s.timeValue(now), key)
	if err != nil {
		return fmt.Errorf("discard content: %w", err)
	}

	return nil
}

// ReferInput makes available input the one of a start. Content that's being
// written or deleted can't be referred to, and a start keeps its first input.
func (s Store) ReferInput(ctx context.Context, projectID, startID, contentID string) error {
	project, projectErr := s.database.ID("project", projectID)
	start, startErr := s.database.ID("workload_start", startID)
	content, contentErr := s.database.ID("workload_content", contentID)

	err := errors.Join(projectErr, startErr, contentErr)
	if err != nil {
		return err
	}

	return s.transaction(ctx, func(transaction *sql.Tx) error {
		lockStart := "SELECT id FROM workload_starts WHERE id=$1 AND project_id=$2" + s.forUpdate()

		err := dialect.WriteOne(transaction.QueryRowContext(ctx, lockStart, start, project),
			workload.ErrNotFound)
		if err != nil {
			return err
		}

		lock := `SELECT id FROM workload_content WHERE id=$1 AND project_id=$2 AND kind='input'
			AND state='available'` + s.forUpdate()

		err = dialect.WriteOne(transaction.QueryRowContext(ctx, lock, content, project),
			workload.ErrContentNotAvailable)
		if err != nil {
			return err
		}

		const refer = `UPDATE workload_starts SET input_content_id=$1
			WHERE id=$2 AND (input_content_id IS NULL OR input_content_id=$1) RETURNING id`

		return dialect.WriteOne(transaction.QueryRowContext(ctx, refer, content, start),
			workload.ErrContentNotAvailable)
	})
}

// ExpiredContent returns a page of content that's ready to be marked for
// deletion, after the ID of the last page. The first page comes after "".
func (s Store) ExpiredContent(
	ctx context.Context, now, unreferencedBefore time.Time, after string,
) ([]string, error) {
	const query = `SELECT id FROM workload_content WHERE id>$3 AND ` + expired + `
		ORDER BY id LIMIT $4`

	cursor, err := s.cursor(after)
	if err != nil {
		return nil, err
	}

	rows, err := s.database.DB.QueryContext(ctx, query,
		s.timeValue(now), s.timeValue(unreferencedBefore), cursor, contentPage)
	if err != nil {
		return nil, fmt.Errorf("list expired content: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var ids []string

	for rows.Next() {
		var key, identifier string

		err = rows.Scan(&key)
		if err == nil {
			identifier, err = s.database.PublicID("workload_content", key)
		}

		if err != nil {
			return nil, fmt.Errorf("read expired content: %w", err)
		}

		ids = append(ids, identifier)
	}

	return ids, errors.Join(rows.Err())
}

// cursor spells the ID after which a page starts.
func (s connection) cursor(after string) (string, error) {
	switch {
	case after != "":
		return s.database.ID("workload_content", after)
	case s.database.Postgres:
		return "00000000-0000-0000-0000-000000000000", nil
	default:
		return "", nil
	}
}

// MarkContent marks one piece of content for deletion, if it's still expired
// once the transaction holds its row. Otherwise it changes nothing.
func (s Store) MarkContent(
	ctx context.Context, id string, now, unreferencedBefore time.Time,
) error {
	key, err := s.database.ID("workload_content", id)
	if err != nil {
		return err
	}

	return s.transaction(ctx, func(transaction *sql.Tx) error {
		// A reference holds this lock. The update after it then sees the reference.
		lock := "SELECT id FROM workload_content WHERE id=$1" + s.forUpdate()

		err := dialect.WriteOne(transaction.QueryRowContext(ctx, lock, key), workload.ErrNotFound)
		if errors.Is(err, workload.ErrNotFound) {
			return nil
		}

		if err != nil {
			return err
		}

		const mark = `UPDATE workload_content SET state='deleting', deleting_at=$1
			WHERE id=$3 AND ` + expired

		_, err = transaction.ExecContext(ctx, mark,
			s.timeValue(now), s.timeValue(unreferencedBefore), key)
		if err != nil {
			return fmt.Errorf("mark content: %w", err)
		}

		return nil
	})
}

// DeletingContent returns a page of the content that's marked for deletion, with
// its ID and object.
func (s Store) DeletingContent(ctx context.Context, after string) ([]workload.Content, error) {
	const query = `SELECT id, object_name, object_nuid FROM workload_content
		WHERE state='deleting' AND id>$1 ORDER BY id LIMIT $2`

	cursor, err := s.cursor(after)
	if err != nil {
		return nil, err
	}

	rows, err := s.database.DB.QueryContext(ctx, query, cursor, contentPage)
	if err != nil {
		return nil, fmt.Errorf("list deleting content: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var page []workload.Content

	for rows.Next() {
		var (
			content workload.Content
			key     string
			nuid    sql.NullString
		)

		err = rows.Scan(&key, &content.ObjectName, &nuid)
		if err == nil {
			content.ID, err = s.database.PublicID("workload_content", key)
		}

		if err != nil {
			return nil, fmt.Errorf("read deleting content: %w", err)
		}

		content.ObjectNUID = nuid.String
		page = append(page, content)
	}

	return page, errors.Join(rows.Err())
}

// RemoveContent deletes the record of content whose object is gone. A record
// that a row refers to stays, because the database refuses its deletion.
func (s Store) RemoveContent(ctx context.Context, id string) error {
	key, err := s.database.ID("workload_content", id)
	if err != nil {
		return err
	}

	const remove = "DELETE FROM workload_content WHERE id=$1 AND state='deleting'"

	_, err = s.database.DB.ExecContext(ctx, remove, key)
	if err != nil {
		return fmt.Errorf("delete content record: %w", err)
	}

	return nil
}

// HasContent says whether a record names this object, by its name or its NUID.
func (s Store) HasContent(ctx context.Context, objectName, nuid string) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM workload_content
		WHERE object_name=$1 OR object_nuid=$2)`

	var found bool

	err := s.database.DB.QueryRowContext(ctx, query, objectName, nuid).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("look for content: %w", err)
	}

	return found, nil
}
