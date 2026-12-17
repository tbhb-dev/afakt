// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import "context"

// Store persists events by sequence number.
type Store interface {
	WriteEvent(ctx context.Context, seq int64, body string) error
	ReadEvent(ctx context.Context, seq int64) (string, error)
}
