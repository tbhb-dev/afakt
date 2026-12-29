// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import "time"

// Record is one workload on the server. A missing time is zero.
type Record struct {
	ID, ProjectID, Name    string
	Spec                   StoredSpec
	CreatedAt              time.Time
	FirstClaimedAt         time.Time
	TTL                    time.Duration
	LastReservation        uint64
	WorkerID               string
	State                  State
	// Reason says why the server ended the workload without a plan.
	Reason                 string
	TerminationRequestedAt time.Time
	TerminatedAt, EndedAt  time.Time
	Revision               uint64
}

// StoredSpec is the complete JSON document for one job. Its command can hold
// private data. Only the API decodes it, against the WorkloadSpec schema.
type StoredSpec string

// State describes the whole workload, including the time between starts.
type State string

// Only Terminated and Lost are final.
const (
	Waiting      State = "waiting"
	Provisioning State = "provisioning"
	Created      State = "created"
	Running      State = "running"
	Exited       State = "exited"
	Terminating  State = "terminating"
	Terminated   State = "terminated"
	Quarantined  State = "quarantined"
	Lost         State = "lost"
)

// ErrNotFound also covers a workload outside the caller's project.
const ErrNotFound Error = "no such workload"

// RequestNamespace keeps the request keys of two kinds of callers apart, so
// that neither can reach the other's starts.
type RequestNamespace string

// A caller sends its own keys in APIRequests. The server makes up the keys of
// InternalRequests.
const (
	APIRequests      RequestNamespace = "api"
	InternalRequests RequestNamespace = "internal"
)

// Start records one use of a workload. Command is private JSON until the API
// checks it. A zero deadline, number or time means it hasn't been set.
type Start struct {
	ID, WorkloadID, ProjectID string
	RequestNamespace          RequestNamespace
	RequestKey, RequestDigest string
	CreatedAt, Age            time.Time
	Command                   string
	ActiveDeadline            time.Duration
	Exclusive                 bool
	ExclusiveText             *string
	State                     StartState
	// The reservation stays on a start that has ended, if it had one.
	WorkerID                       string
	Reservation                    uint64
	ReservedAt, ClaimedAt          time.Time
	StartedAt, FinishedAt, EndedAt time.Time
	StopRequestedAt                time.Time
	StopReason                     string
	// A claimed start can have an outcome before its cleanup is confirmed.
	Outcome  Outcome
	Reason   string
	ExitCode *int
	// The last time that a worker didn't take the start: its name, the reason and
	// its text. Refusals counts the failed tries, and RetryAfter is when the
	// next one is due.
	RefusedBy, RefusalReason, RefusalMessage string
	Refusals                                 int
	RetryAfter                               time.Time
	// WorkerReportedAt is when the worker of the reservation last reported.
	WorkerReportedAt time.Time
	// OutputMissing says that some output of the start is gone for good.
	OutputMissing  bool
	Stdout, Stderr Output
	Revision       uint64
}

// Outcome says how one start ended. An empty one isn't known yet.
type Outcome string

// Only a succeeded start has to have the exit code zero.
const (
	Succeeded Outcome = "succeeded"
	Failed    Outcome = "failed"
	Stopped   Outcome = "stopped"
	StartLost Outcome = "lost"
)

// StartState describes one start.
type StartState string

// Only StartEnded allows a new start.
const (
	StartHeld      StartState = "held"
	StartWaiting   StartState = "waiting"
	StartReserved  StartState = "reserved"
	StartWithdrawn StartState = "withdrawn"
	StartClaimed   StartState = "claimed"
	StartEnded     StartState = "ended"
)
