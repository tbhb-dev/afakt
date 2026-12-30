// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// NotStartedReason is the reason of an end whose virtual machine never got to
// the point where a command may run.
const NotStartedReason = "not-started"

// The reasons of a boot that failed before a command could run.
const (
	BootFailedReason = "boot-failed"
	ImageReason      = "image-not-ready"
	// InputReason is that of a start whose input the server no longer has.
	InputReason = "input-unavailable"
)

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
	// Cause is the host's reason to end the start. It's nil without one.
	Cause *Cause
	// Unclaimed says that the intent to claim is stored, and no answer to the
	// claim is. Only the same claim again says what stands.
	Unclaimed bool
	// Claimed says that a receipt is stored, which alone allows a boot.
	Claimed bool
	// Unbooted says that the start is claimed and no boot of it has begun.
	Unbooted bool
	// Deadline is when the command has to end, and ExpiresAt when the workload's
	// time to live ends. Both are of the stored receipt, and zero without a limit.
	Deadline, ExpiresAt time.Time
	// HasInput says that the folder has the whole input of the start.
	HasInput bool
}

// Overdue says which limit of a start that may still run is over at now, or
// nothing. A start that already has an exit or a reason to end has none, and
// neither has one whose boot is past and whose machine nothing holds: that one
// ended before anybody stopped it.
func (f Folder) Overdue(now time.Time) string {
	if f.Cause != nil || f.ExitCode != nil || f.Answer != "" || !f.Held && !f.Unbooted {
		return ""
	}

	return Expired(now, f.Deadline, f.ExpiresAt)
}

// Waits says that no machine of the start has booted, and one still may: the
// claim has no answer, or the boot is due.
func (f Folder) Waits() bool { return f.Unclaimed || f.Unbooted && f.Cause == nil }

// TakesRoom says whether the start counts against the worker's room: from the
// intent to claim it until its virtual machine is proven gone.
func (f Folder) TakesRoom() bool { return f.Answer == "" && (!f.Gone || f.Waits()) }

// Cause is why the host ends a start, such as a stop. The first one that the
// host has stored stays.
type Cause struct {
	Reason string
	At     time.Time
	// Grace is the time between TERM and KILL of the main process.
	Grace time.Duration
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
	return StartReport{
		ID: f.StartID, Reservation: f.Reservation, Phase: f.phase(), StartedAt: f.StartedAt,
		Progress: nil,
	}
}

// Result is how the start ran. It's false until that's decided: the main process
// has ended, or the virtual machine is gone.
func (f Folder) Result() (Result, bool) {
	var result Result

	if f.ExitCode == nil && (!f.Gone || f.Waits()) {
		return result, false
	}

	result.ExitCode = f.ExitCode
	result.StartedAt, result.FinishedAt = f.StartedAt, f.FinishedAt
	// A worker keeps no output of these workloads yet.
	result.Stdout.Missing, result.Stderr.Missing = true, true

	switch {
	case f.overrules():
		result.ExitCode, result.Reason = nil, f.Cause.Reason
	case f.ExitCode != nil:
	case f.Marker:
		result.Reason = LostReason
	default:
		result.Reason = NotStartedReason
	}

	return result, true
}

// overrules says whether the host's reason stands in place of the exit: there's
// one, and no exit that came before it.
func (f Folder) overrules() bool {
	return f.Cause != nil && (f.ExitCode == nil || !f.FinishedAt.Before(f.Cause.At))
}

// phase is how far the start is.
func (f Folder) phase() Phase {
	switch {
	case f.Cause != nil:
		return Ending
	case f.Unclaimed:
		return Preparing
	case f.Unbooted && f.StartedAt.IsZero():
		return Starting
	case !f.Held || f.ExitCode != nil:
		return Ending
	default:
		return f.alive()
	}
}

// alive is how far a start is whose supervisor or launch runs.
func (f Folder) alive() Phase {
	switch {
	case !f.StartedAt.IsZero():
		return Running
	case f.Marker || f.Claimed:
		return Starting
	default:
		return Preparing
	}
}
