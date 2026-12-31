// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// The limits on a start whose worker goes silent or gets no further.
const (
	// PrepareLimit is how long a preparation may get no further, also before
	// the worker has listed it at all.
	PrepareLimit = 2 * time.Minute
	// UnreachableAfter is how long a worker may go without a report before a
	// start that it has claimed shows as unreachable.
	UnreachableAfter = time.Minute
)

// Reservation is what the server knows of one that no worker has claimed.
type Reservation struct {
	ReservedAt, ReportedAt time.Time
	// ProgressedAt is when the preparation last got further. It's zero while the
	// worker's reports haven't listed the start.
	ProgressedAt time.Time
}

// Verdict says what becomes of a reservation.
type Verdict int

// Only Keeps leaves the reservation as it is.
const (
	Keeps Verdict = iota
	// Silent is a worker that hasn't reported for [Silence].
	Silent
	// Unlisted is a worker that reports and hasn't listed the start.
	Unlisted
	// Stalled is a preparation that got no further.
	Stalled
)

// Judge says what becomes of the reservation at now. watching is since when the
// server has judged: what happened before counts as if it happened then, so
// that a server that was down takes back nothing before a worker had the time
// to report.
func (r Reservation) Judge(now, watching time.Time) Verdict {
	since := func(instant time.Time) time.Duration {
		if instant.Before(watching) {
			instant = watching
		}

		return now.Sub(instant)
	}

	switch {
	case since(r.ReportedAt) > Silence:
		return Silent
	case r.ProgressedAt.IsZero() && since(r.ReservedAt) >= PrepareLimit:
		return Unlisted
	case !r.ProgressedAt.IsZero() && since(r.ProgressedAt) >= PrepareLimit:
		return Stalled
	default:
		return Keeps
	}
}
