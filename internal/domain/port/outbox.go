// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ErrOutboxClaimLost means the message was reclaimed or already published.
var ErrOutboxClaimLost = errors.New("outbox claim lost")

// OutboxMessage holds the rendered event for durable delivery.
type OutboxMessage struct {
	ID, Subject, EventDocument string
}

// OutboxClaim is a message reserved for one publisher. ClaimedAt is its fence.
type OutboxClaim struct {
	OutboxMessage

	ClaimedAt time.Time
}

// OutboxTx lists the writes that can commit with a message.
type OutboxTx interface {
	InsertWorkload(ctx context.Context, record workload.Resource) error
	UpdateWorkloadState(
		ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
	) error
}
