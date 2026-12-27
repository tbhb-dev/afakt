// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const outboxLease = "60 seconds" // How long a claim lasts.

var errClaimLimit = errors.New("outbox claim limit must be positive")

// OutboxTx lists the writes that can commit with a message.
type OutboxTx interface {
	InsertWorkload(ctx context.Context, record workload.Resource) error
	UpdateWorkloadState(
		ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
	) error
}

// WithOutbox commits a change and the message that reports it together. An
// error from either leaves neither.
func (s Store) WithOutbox(
	ctx context.Context, message workload.OutboxMessage, change func(OutboxTx) error,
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

// ClaimOutbox favors the longest-waiting, so a failing message can't block others.
func (s Store) ClaimOutbox(ctx context.Context, limit int) ([]workload.OutboxClaim, error) {
	if limit <= 0 {
		return nil, errClaimLimit
	}

	_, claimed, expired := s.outboxClock()
	claimable := `published_at IS NULL AND (updated_at=created_at OR updated_at<=` + expired + `)`

	lock := map[bool]string{true: " FOR UPDATE SKIP LOCKED"}[s.postgres]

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

	var claims []workload.OutboxClaim

	for rows.Next() {
		var (
			claim workload.OutboxClaim
			key   string
		)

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
func (s Store) FinishOutbox(ctx context.Context, claim workload.OutboxClaim) error {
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
		return workload.ErrOutboxClaimLost
	}

	return errors.Join(err)
}

// outboxClock returns SQL for now, a new claim's time and the lapse cutoff.
func (s Store) outboxClock() (string, string, string) {
	if s.postgres {
		current := s.now()

		return current, current, current + "-interval '" + outboxLease + "'"
	}

	const layout = "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now'"
	// Random microseconds keep claims distinct on SQLite's millisecond clock.
	claimed := "strftime('%Y-%m-%dT%H:%M:%f', 'now') || printf('%03dZ', 1+abs(random()%999))"

	return layout + ")", claimed, layout + ", '-" + outboxLease + "')"
}
