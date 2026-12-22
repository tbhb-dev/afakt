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

// WithOutbox commits the resource change and its event together. The callback
// must use the supplied transaction-bound store and return any write error.
func (s Store) WithOutbox(
	ctx context.Context,
	message port.OutboxMessage,
	change func(Store) error,
) error {
	return s.transaction(ctx, func(store Store) error {
		key, err := store.databaseID("outbox_message", message.ID)
		if err != nil {
			return err
		}

		err = change(store)
		if err != nil {
			return err
		}

		const query = `INSERT INTO outbox_messages (id, subject, event_document) VALUES ($1,$2,$3)`

		_, err = store.tx.ExecContext(ctx, query, key, message.Subject, message.EventDocument)

		return errors.Join(err)
	})
}

// PublishOutbox claims one pending message and finishes it only after publish
// acknowledges delivery. The transaction holds the claim until commit or rollback.
// The publisher must tolerate a retry with the same ID after a failed commit.
func (s Store) PublishOutbox(
	ctx context.Context,
	publish func(port.OutboxMessage) error,
) (bool, error) {
	var claimed bool

	err := s.transaction(ctx, func(store Store) error {
		var (
			message port.OutboxMessage
			key     string
		)

		pending := `SELECT id FROM outbox_messages WHERE published_at IS NULL ORDER BY id LIMIT 1`
		if store.postgres {
			pending += ` FOR UPDATE SKIP LOCKED`
		}

		// #nosec G202 -- The SQL fragments select only fixed dialect-specific statements.
		query := `UPDATE outbox_messages SET updated_at=` + store.now() + ` WHERE id=(` + pending + `)
			AND published_at IS NULL RETURNING id, subject, event_document`

		err := store.tx.QueryRowContext(ctx, query).
			Scan(&key, &message.Subject, &message.EventDocument)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("claim outbox: %w", err)
		}

		message.ID, err = store.publicID("outbox_message", key)
		if err != nil {
			return err
		}

		err = publish(message)
		if err != nil {
			return err
		}

		query = `UPDATE outbox_messages SET published_at=` + store.now() + `, updated_at=` + store.now() + ` WHERE id=$1`
		_, err = store.tx.ExecContext(ctx, query, key)
		claimed = err == nil

		return errors.Join(err)
	})

	return claimed && err == nil, err
}

func (s Store) transaction(ctx context.Context, change func(Store) error) error {
	if s.tx != nil {
		return ErrConflict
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

	return errors.Join(transaction.Commit())
}

func (s Store) now() string {
	if s.postgres {
		return "now()"
	}

	return "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')"
}

type connection interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

//nolint:ireturn // Both the database pool and its transaction implement the same SQL operations.
func (s Store) connection() connection {
	if s.tx != nil {
		return s.tx
	}

	return s.db
}
