// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// StopAction is what a request to stop does to a start.
type StopAction int

const (
	// StopNothing is for a start that has ended, or has a stop that the new one
	// doesn't shorten.
	StopNothing StopAction = iota
	// StopMarks marks a claimed start, which keeps its room until its worker
	// confirms the end.
	StopMarks
	// StopEnds ends a start without a claim at once, with [StopUnclaimed].
	StopEnds
	// StopShortens brings the KILL of a claimed start's stop nearer.
	StopShortens
)

// StopOf says what a stop with grace does to a start.
func StopOf(start StartRecord, grace time.Duration) StopAction {
	switch {
	case start.State == workloads.StartEnded:
		return StopNothing
	case !start.StopRequestedAt.IsZero():
		if start.State == workloads.StartClaimed && start.Grace != nil && grace < *start.Grace {
			return StopShortens
		}

		return StopNothing
	case start.State == workloads.StartClaimed:
		return StopMarks
	default:
		return StopEnds
	}
}

// MarkStop returns a claimed start with a stop that begins with signal. control
// is the worker's next control number, which the worker learns the stop with.
func MarkStop(
	start StartRecord, control int64, signal workloads.Signal, grace time.Duration, now time.Time,
) StartRecord {
	start.StopRequestedAt, start.StopReason = now, RequestedStop
	start.StopControl, start.Grace, start.StopSignal = control, &grace, signal

	return start
}

// ShortenStop returns a start whose stop now has grace. The signal of the first
// stop stays. control is new, so that the worker learns of it.
func ShortenStop(start StartRecord, control int64, grace time.Duration) StartRecord {
	start.StopControl, start.Grace = control, &grace

	return start
}
