// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// RequestedStop is the reason of a stop that the workload's owner asked for.
const RequestedStop = "user-request"

// The time between TERM and KILL at a stop, without one of the request's own,
// and at most.
const (
	DefaultTerminationGrace = 10 * time.Second
	MaxTerminationGrace     = time.Minute
)

// Notice says that a worker has a new stop to learn of. The zero value means
// that it has none.
type Notice struct {
	WorkerID string
	// Number is the stop's place in the worker's sequence of claims and stops.
	Number int64
}

// ExpiredReason is the reason of an end at the workload's time to live.
const ExpiredReason = "ttl-expired"

// Expired says which limit of a start is over at now: its deadline, or its
// workload's time to live. A zero time is no limit, and the earlier one counts.
// It returns "" while neither is over.
func Expired(now, deadline, expires time.Time) string {
	over := func(limit time.Time) bool { return !limit.IsZero() && !now.Before(limit) }

	switch {
	case over(deadline) && (!over(expires) || !expires.Before(deadline)):
		return DeadlineReason
	case over(expires):
		return ExpiredReason
	default:
		return ""
	}
}
