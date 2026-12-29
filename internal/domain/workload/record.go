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

// Start records one use of a workload. Command is private JSON until the API
// checks it. A zero deadline or end time means it hasn't been set.
type Start struct {
	ID, WorkloadID, ProjectID string
	RequestKey, RequestDigest string
	CreatedAt, Age            time.Time
	Command                   string
	ActiveDeadline            time.Duration
	Exclusive                 bool
	ExclusiveText             *string
	State                     StartState
	EndedAt                   time.Time
	Revision                  uint64
}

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
