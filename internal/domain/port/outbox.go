// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

// OutboxMessage holds the rendered event for durable delivery.
type OutboxMessage struct {
	ID, Subject, EventDocument string
}
