// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package events

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// beforeAll is an ID that comes before every ID of a row.
const beforeAll = "00000000-0000-0000-0000-000000000000"

// Message is a row of the outbox that waits to be published.
type Message struct {
	// ID is the row's ID, which is also the ID of the message in NATS.
	ID      string
	Subject string
	// Document is the event, as the database gives it.
	Document []byte
}

// Outbox reads, marks, and deletes the rows of the outbox, for the relay.
type Outbox struct{ handle *database.Handle }

// NewOutbox returns the outbox of the database of handle.
func NewOutbox(handle *database.Handle) Outbox { return Outbox{handle: handle} }

// Pending returns at most limit rows that aren't published, in ID order. They
// come after the row with the ID after, or from the first one if after is empty.
func (o Outbox) Pending(ctx context.Context, after string, limit int) ([]Message, error) {
	querier, err := o.handle.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the outbox: %w", err)
	}

	if after == "" {
		after = beforeAll
	}

	const query = `SELECT id, subject, event_document FROM outbox_messages
		WHERE published_at IS NULL AND id > $1 ORDER BY id LIMIT $2`

	rows, err := querier.QueryContext(ctx, query, after, limit)
	if err != nil {
		return nil, fmt.Errorf("read the outbox: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what went wrong.

	var messages []Message

	for rows.Next() {
		var message Message

		err = rows.Scan(&message.ID, &message.Subject, &message.Document)
		if err != nil {
			return nil, fmt.Errorf("read a row of the outbox: %w", err)
		}

		messages = append(messages, message)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read the outbox: %w", err)
	}

	return messages, nil
}

// MarkPublished says that the rows with these IDs are published now, in one
// statement. A row keeps the time of its first mark.
func (o Outbox) MarkPublished(ctx context.Context, identifiers []string) error {
	if len(identifiers) == 0 {
		return nil
	}

	querier, err := o.handle.Querier(ctx)
	if err != nil {
		return fmt.Errorf("mark published rows: %w", err)
	}

	placeholders := make([]string, len(identifiers))
	arguments := make([]any, len(identifiers))

	for i, identifier := range identifiers {
		placeholders[i], arguments[i] = "$"+strconv.Itoa(i+1), identifier
	}

	// Only the database's clock and placeholders go into the text.
	query := fmt.Sprintf(`UPDATE outbox_messages SET published_at=%[1]s, updated_at=%[1]s
		WHERE published_at IS NULL AND id IN (%[2]s)`,
		o.handle.Now(), strings.Join(placeholders, ","))

	_, err = querier.ExecContext(ctx, query, arguments...)
	if err != nil {
		return fmt.Errorf("mark published rows: %w", err)
	}

	return nil
}

// DeletePublished deletes the rows that were published longer than age ago, by
// the database's clock. It never deletes a row that isn't published.
func (o Outbox) DeletePublished(ctx context.Context, age time.Duration) error {
	querier, err := o.handle.Querier(ctx)
	if err != nil {
		return fmt.Errorf("delete published rows: %w", err)
	}

	var now database.Time

	// The clock that marked the rows also says how old they are.
	err = errors.Join(querier.QueryRowContext(ctx, "SELECT "+o.handle.Now()).Scan(&now))
	if err != nil {
		return fmt.Errorf("read the database's clock: %w", err)
	}

	const query = "DELETE FROM outbox_messages WHERE published_at < $1"

	_, err = querier.ExecContext(ctx, query, o.handle.TimeValue(now.Add(-age)))
	if err != nil {
		return fmt.Errorf("delete published rows: %w", err)
	}

	return nil
}
