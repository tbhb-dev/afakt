// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import "errors"

// ErrOutboxClaimLost means the claim lapsed or the message was already published.
var ErrOutboxClaimLost = errors.New("outbox claim lost")

// OutboxMessage holds the rendered event for durable delivery.
type OutboxMessage struct {
	ID, Subject, EventDocument string
}

// OutboxClaim reserves a message for one publisher for a minute of database
// time. Order isn't guaranteed. Claims offer each committed message until one is
// marked, so delivery can repeat: deduplicate by ID and mark within the minute.
type OutboxClaim struct {
	OutboxMessage

	Token string
}
