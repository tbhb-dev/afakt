// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// StopAction is what a request to stop does to an instance.
type StopAction int

const (
	// StopNothing is for an instance that has ended, or has a stop that the new one
	// doesn't shorten.
	StopNothing StopAction = iota
	// StopMarks marks a claimed instance, which keeps its room until its worker
	// confirms the end.
	StopMarks
	// StopEnds ends an instance without a claim at once, with [StopUnclaimed].
	StopEnds
	// StopShortens brings the KILL of a claimed instance's stop nearer.
	StopShortens
)

// StopOf says what a stop with grace does to an instance.
func StopOf(instance InstanceRecord, grace time.Duration) StopAction {
	switch {
	case instance.State == workloads.InstanceEnded:
		return StopNothing
	case !instance.StopRequestedAt.IsZero():
		if instance.State == workloads.InstanceClaimed && instance.Grace != nil &&
			grace < *instance.Grace {
			return StopShortens
		}

		return StopNothing
	case instance.State == workloads.InstanceClaimed:
		return StopMarks
	default:
		return StopEnds
	}
}

// MarkStop returns a claimed instance with a stop that begins with signal. control
// is the worker's next control number, which the worker learns the stop with.
func MarkStop(
	instance InstanceRecord,
	control int64,
	signal workloads.Signal,
	grace time.Duration,
	now time.Time,
) InstanceRecord {
	instance.StopRequestedAt, instance.StopReason = now, RequestedStop
	instance.StopControl, instance.Grace, instance.StopSignal = control, &grace, signal

	return instance
}

// ShortenStop returns an instance whose stop now has grace. The signal of the first
// stop stays. control is new, so that the worker learns of it.
func ShortenStop(instance InstanceRecord, control int64, grace time.Duration) InstanceRecord {
	instance.StopControl, instance.Grace = control, &grace

	return instance
}
