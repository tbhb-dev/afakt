// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"time"

	"go.tbhb.dev/afakt/internal/platform/history"
)

// Attribution says who makes a change, and when.
type Attribution struct {
	At    time.Time
	Actor history.Actor
}

// newAttribution is a change by an actor without an ID, at the clock's time. Neither
// database keeps more than microseconds.
func newAttribution(now func() time.Time, kind history.ActorKind) Attribution {
	return Attribution{
		At:    now().UTC().Truncate(time.Microsecond),
		Actor: history.Actor{Kind: kind, ID: ""},
	}
}
