// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlink

import (
	"math"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/boottime"
)

// Clock tells the time that tokens and waits go by.
type Clock interface {
	// Now is the time since a fixed point. It never jumps, and it goes on while the computer sleeps.
	Now() time.Duration
	// After receives once, after at least this long.
	After(wait time.Duration) <-chan time.Time
}

// SystemClock is the computer's clock. A test sets its own instead.
type SystemClock struct{}

// Now is past the end of every token if the computer can't say what time it is.
func (SystemClock) Now() time.Duration {
	now, err := boottime.Now()
	if err != nil {
		return math.MaxInt64
	}

	return now
}

// After is [time.After].
func (SystemClock) After(wait time.Duration) <-chan time.Time { return time.After(wait) }
