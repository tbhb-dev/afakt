// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// outboxLease is how long a claim keeps a message from other publishers.
const outboxLease = time.Minute

// WithOutbox commits a change and the message that reports it together. An
// error from either leaves neither.
func (s Store) WithOutbox(
	ctx context.Context, message port.OutboxMessage, change func(port.OutboxTx) error,
) error {
	key, err := s.databaseID("outbox_message", message.ID)
	if err != nil {
		return err
	}

	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	s.tx = transaction

	err = change(s)
	if err != nil {
		return err
	}

	const query = `INSERT INTO outbox_messages (id, subject, event_document) VALUES ($1,$2,$3)`

	_, err = transaction.ExecContext(ctx, query, key, message.Subject, message.EventDocument)
	if err != nil {
		return fmt.Errorf("insert outbox message: %w", err)
	}

	return errors.Join(transaction.Commit())
}

// ClaimOutbox reserves up to limit messages, oldest ID first, for one minute.
// An unpublished row's updated_at is its claim time, or created_at if never
// claimed. Delivery can repeat, so publishers deduplicate by ID.
func (s Store) ClaimOutbox(
	ctx context.Context, now time.Time, limit int,
) ([]port.OutboxClaim, error) {
	now = now.UTC().Truncate(time.Microsecond)

	const claimable = `published_at IS NULL AND (updated_at=created_at OR updated_at<=$1)`

	lock := ""
	if s.postgres {
		lock = " FOR UPDATE SKIP LOCKED"
	}

	// #nosec G202 -- Only fixed SQL fragments are joined.
	query := `WITH next AS MATERIALIZED (SELECT id FROM outbox_messages WHERE ` + claimable +
		` ORDER BY id LIMIT $2` + lock + `)
		UPDATE outbox_messages SET updated_at=$3 WHERE id IN (SELECT id FROM next) AND ` + claimable + `
		RETURNING id, subject, event_document`

	expired := s.boundTime(now.Add(-outboxLease))

	rows, err := s.db.QueryContext(ctx, query, expired, limit, s.boundTime(now))
	if err != nil {
		return nil, fmt.Errorf("claim outbox: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var claims []port.OutboxClaim

	for rows.Next() {
		var (
			claim port.OutboxClaim
			key   string
		)

		err = rows.Scan(&key, &claim.Subject, &claim.EventDocument)
		if err != nil {
			return nil, fmt.Errorf("scan outbox claim: %w", err)
		}

		claim.ID, err = s.publicID("outbox_message", key)
		if err != nil {
			return nil, err
		}

		claim.ClaimedAt = now
		claims = append(claims, claim)
	}

	slices.SortFunc(claims, func(a, b port.OutboxClaim) int { return strings.Compare(a.ID, b.ID) })

	return claims, errors.Join(rows.Err())
}

// FinishOutbox marks a message published while the caller still holds its claim.
func (s Store) FinishOutbox(ctx context.Context, claim port.OutboxClaim, now time.Time) error {
	key, err := s.databaseID("outbox_message", claim.ID)
	if err != nil {
		return err
	}

	const query = `UPDATE outbox_messages SET published_at=$1, updated_at=$1
		WHERE id=$2 AND published_at IS NULL AND updated_at=$3 RETURNING id`

	err = s.db.QueryRowContext(ctx, query, s.boundTime(now), key, s.boundTime(claim.ClaimedAt)).
		Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return port.ErrOutboxClaimLost
	}

	return errors.Join(err)
}

// boundTime matches the stored form: SQLite compares timestamps as text.
func (s Store) boundTime(value time.Time) any {
	if s.postgres {
		return value.UTC()
	}

	return value.UTC().Format("2006-01-02T15:04:05.000000Z")
}

type connection interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

//nolint:ireturn // The pool and a transaction run the same SQL.
func (s Store) connection() connection {
	if s.tx != nil {
		return s.tx
	}

	return s.db
}
