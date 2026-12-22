// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ErrOutboxClaimLost means the claim lapsed or the message was already published.
var ErrOutboxClaimLost = errors.New("outbox claim lost")

// OutboxMessage holds the rendered event for durable delivery.
type OutboxMessage struct {
	ID, Subject, EventDocument string
}

// OutboxClaim reserves a message for one publisher for a minute of database
// time. Token fences the claim and means nothing to the publisher.
//
// Order isn't guaranteed: IDs don't follow commit order, and lapsed claims
// reorder messages. Claiming offers each committed message until one publisher
// marks it, so delivery can repeat. Deduplicate by ID and mark within the minute.
type OutboxClaim struct {
	OutboxMessage

	Token string
}

// OutboxTx lists the writes that can commit with a message.
type OutboxTx interface {
	InsertWorkload(ctx context.Context, record workload.Resource) error
	UpdateWorkloadState(ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64) error
}
