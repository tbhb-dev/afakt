// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// outboxLease is how long a claim keeps a message from other publishers.
const outboxLease = "60 seconds"

var errClaimLimit = errors.New("outbox claim limit must be positive")

// WithOutbox commits a change and the message that reports it together. An
// error from either leaves neither.
func (s Store) WithOutbox(ctx context.Context, message port.OutboxMessage, change func(port.OutboxTx) error) error {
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

// ClaimOutbox reserves up to limit messages for one minute, those waiting
// longest first, so a failing message can't hold back the rest.
// An unpublished row's updated_at is its claim time, or created_at if never claimed.
func (s Store) ClaimOutbox(ctx context.Context, limit int) ([]port.OutboxClaim, error) {
	if limit <= 0 {
		return nil, errClaimLimit
	}

	_, claimed, expired := s.outboxClock()
	claimable := `published_at IS NULL AND (updated_at=created_at OR updated_at<=` + expired + `)`

	lock := ""
	if s.postgres {
		lock = " FOR UPDATE SKIP LOCKED"
	}

	// #nosec G202 -- Only fixed SQL fragments are joined.
	query := `WITH next AS MATERIALIZED (SELECT id FROM outbox_messages WHERE ` + claimable +
		` ORDER BY updated_at, id LIMIT $1` + lock + `)
		UPDATE outbox_messages SET updated_at=` + claimed + `
		WHERE id IN (SELECT id FROM next) AND ` + claimable + `
		RETURNING id, subject, event_document, CAST(updated_at AS text)`

	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("claim outbox: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var claims []port.OutboxClaim

	for rows.Next() {
		var claim port.OutboxClaim

		key := ""
		err = rows.Scan(&key, &claim.Subject, &claim.EventDocument, &claim.Token)
		if err != nil {
			return nil, fmt.Errorf("scan outbox claim: %w", err)
		}

		claim.ID, err = s.publicID("outbox_message", key)
		if err != nil {
			return nil, err
		}

		claims = append(claims, claim)
	}

	return claims, errors.Join(rows.Err())
}

// FinishOutbox marks a message published while the caller's claim is live.
func (s Store) FinishOutbox(ctx context.Context, claim port.OutboxClaim) error {
	key, err := s.databaseID("outbox_message", claim.ID)
	if err != nil {
		return err
	}

	now, _, expired := s.outboxClock()
	// #nosec G202 -- Only fixed SQL fragments are joined.
	query := `UPDATE outbox_messages SET published_at=` + now + `, updated_at=` + now + `
		WHERE id=$1 AND published_at IS NULL AND CAST(updated_at AS text)=$2
		AND updated_at>` + expired + ` RETURNING id`

	err = s.db.QueryRowContext(ctx, query, key, claim.Token).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return port.ErrOutboxClaimLost
	}

	return errors.Join(err)
}

// outboxClock returns SQL for now, a new claim's time and the lapse cutoff.
func (s Store) outboxClock() (now, claimed, expired string) {
	if s.postgres {
		return "now()", "now()", "now()-interval '" + outboxLease + "'"
	}

	const layout = "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now'"
	// SQLite's clock stops at milliseconds. Random microseconds keep a claim
	// distinct from created_at and from an earlier claim.
	claimed = "strftime('%Y-%m-%dT%H:%M:%f', 'now') || printf('%03dZ', 1+abs(random()%999))"

	return layout + ")", claimed, layout + ", '-" + outboxLease + "')"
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
