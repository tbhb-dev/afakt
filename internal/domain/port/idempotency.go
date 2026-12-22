// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"errors"
	"time"
)

// ErrIdempotencyInFlight means another request owns the current claim.
var ErrIdempotencyInFlight = errors.New("idempotency key in flight")

// ErrIdempotencyKeyReused means the key belongs to a different request digest.
var ErrIdempotencyKeyReused = errors.New("idempotency key reused")

// ErrIdempotencyClaimLost means the request no longer owns the claim.
var ErrIdempotencyClaimLost = errors.New("idempotency claim lost")

// IdempotencyClaim holds either the current request's claim or a completed replay.
type IdempotencyClaim struct {
	ID, Key, RequestSHA256 string
	LockedUntil            time.Time
	Completed              bool
	ResponseStatus         int
	ResponseDocument       string
}
