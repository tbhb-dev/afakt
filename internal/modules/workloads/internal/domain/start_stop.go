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
	// StopNothing is for a start that has ended or has a stop.
	StopNothing StopAction = iota
	// StopMarks marks a claimed start, which keeps its room until its worker
	// confirms the end.
	StopMarks
	// StopEnds ends a start without a claim at once, with [StopUnclaimed].
	StopEnds
)

// StopOf says what a stop does to a start.
func StopOf(start StartRecord) StopAction {
	switch {
	case start.State == workloads.StartEnded || !start.StopRequestedAt.IsZero():
		return StopNothing
	case start.State == workloads.StartClaimed:
		return StopMarks
	default:
		return StopEnds
	}
}

// MarkStop returns a claimed start with a stop. control is the worker's next
// control number, which the worker learns the stop with.
func MarkStop(start StartRecord, control int64, grace time.Duration, now time.Time) StartRecord {
	start.StopRequestedAt, start.StopReason = now, RequestedStop
	start.StopControl, start.Grace = control, &grace

	return start
}
