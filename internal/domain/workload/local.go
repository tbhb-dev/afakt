// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:tagliatelle // The CLI output uses snake case JSON fields.
package workload

import "time"

// LocalState says whether a local workload's supervisor and main process are there.
type LocalState string

// States of a local workload.
const (
	LocalRunning LocalState = "running"          // A process holds the workload, even while it boots.
	LocalExited  LocalState = LocalState(Exited) // It's held, and its main process has ended.
	LocalLost    LocalState = "lost"             // The supervisor is gone and the disks remain.
)

// Local describes a workload on this machine.
type Local struct {
	ID        string     `json:"id"`
	State     LocalState `json:"state"`
	ExitCode  *int       `json:"exit_code,omitempty"` // Set only when State is LocalExited.
	Image     string     `json:"image"`
	CreatedAt time.Time  `json:"created_at"`
}
