// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// NotStartedReason is the reason of an end whose virtual machine never got to
// the point where a command may run.
const NotStartedReason = "not-started"

// EndedAnswer is the answer of a server that has taken the end of a start.
const EndedAnswer = "ended"

// Folder is what a worker's records say about one start of a workload from the
// server.
type Folder struct {
	// Dir has the records.
	Dir, WorkloadID, StartID string
	Reservation              uint64
	// Held says that a supervisor, or a launch, holds the folder's lock.
	Held bool
	// Gone says that the virtual machine is proven gone. It's never true while
	// Held is.
	Gone bool
	// Marker says that a command may have run. It never says that one has.
	Marker bool
	// StartedAt and FinishedAt are the host's, and zero until they're known.
	StartedAt, FinishedAt time.Time
	// ExitCode is nil unless the main process has ended with one.
	ExitCode *int
	// Answer is the server's last word about the start. It's empty until then.
	Answer string
}

// Folders is one look at the folders of the workloads from the server.
type Folders struct {
	Starts []Folder
	// Unread says which folders and records are no evidence, with their paths.
	// With one of them, Starts may lack a start.
	Unread []error
}

// Listed says whether reports still have the start. It leaves them once the
// server has had its last word and the virtual machine is gone.
func (f Folder) Listed() bool { return !f.Gone || f.Answer == "" }

// Entry is the start as a report has it.
func (f Folder) Entry() StartReport {
	phase := Preparing

	switch {
	case !f.Held || f.ExitCode != nil:
		phase = Ending
	case !f.StartedAt.IsZero():
		phase = Running
	case f.Marker:
		phase = Starting
	}

	return StartReport{
		ID: f.StartID, Reservation: f.Reservation, Phase: phase, StartedAt: f.StartedAt,
		Progress: nil,
	}
}

// Result is how the start ran. It's false until that's decided: the main process
// has ended, or the virtual machine is gone.
func (f Folder) Result() (Result, bool) {
	var result Result

	if f.ExitCode == nil && !f.Gone {
		return result, false
	}

	result.ExitCode = f.ExitCode
	result.StartedAt, result.FinishedAt = f.StartedAt, f.FinishedAt
	// A worker keeps no output of these workloads yet.
	result.Stdout.Missing, result.Stderr.Missing = true, true

	switch {
	case f.ExitCode != nil:
	case f.Marker:
		result.Reason = LostReason
	default:
		result.Reason = NotStartedReason
	}

	return result, true
}
