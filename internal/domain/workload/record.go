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
