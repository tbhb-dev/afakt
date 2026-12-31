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
	// StopNothing is for an instance that has ended or has a stop.
	StopNothing StopAction = iota
	// StopMarks marks a claimed instance, which keeps its room until its worker
	// confirms the end.
	StopMarks
	// StopEnds ends an instance without a claim at once, with [StopUnclaimed].
	StopEnds
)

// StopOf says what a stop does to an instance.
func StopOf(instance InstanceRecord) StopAction {
	switch {
	case instance.State == workloads.InstanceEnded || !instance.StopRequestedAt.IsZero():
		return StopNothing
	case instance.State == workloads.InstanceClaimed:
		return StopMarks
	default:
		return StopEnds
	}
}

// MarkStop returns a claimed instance with a stop. control is the worker's next
// control number, which the worker learns the stop with.
func MarkStop(
	instance InstanceRecord,
	control int64,
	grace time.Duration,
	now time.Time,
) InstanceRecord {
	instance.StopRequestedAt, instance.StopReason = now, RequestedStop
	instance.StopControl, instance.Grace = control, &grace

	return instance
}
