// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"cmp"
	"time"
)

// Phase is how far an instance is on its worker.
type Phase string

// An instance passes through these in order, and can skip any of them.
const (
	PhasePreparing Phase = "preparing"
	PhaseStarting  Phase = "starting"
	PhaseRunning   Phase = "running"
	PhaseEnding    Phase = "ending"
)

// InstanceReport is one instance in a worker's report.
type InstanceReport struct {
	ID          string
	Reservation int64
	Phase       Phase
	// StartedAt is when the main process started. It's zero until that's known.
	StartedAt time.Time
	// Progress grows while the preparation gets further. It's nil without one.
	Progress *int64
}

// InstancePhase is where one boot of a workload is, as its callers see it.
type InstancePhase string

// An instance that no worker has claimed waits. A claimed one provisions until
// its main process has started, runs, and stops once afakt ends it. The last
// three are final.
const (
	InstancePhaseWaiting      InstancePhase = "waiting"
	InstancePhaseProvisioning InstancePhase = "provisioning"
	InstancePhaseRunning      InstancePhase = "running"
	InstancePhaseStopping     InstancePhase = "stopping"
	InstancePhaseSucceeded    InstancePhase = "succeeded"
	InstancePhaseFailed       InstancePhase = "failed"
	InstancePhaseLost         InstancePhase = "lost"
)

// Status returns the instance's phase and the reason beside it, which is empty
// if none is known. A claimed instance with an outcome stops until its end is
// confirmed, because its virtual machine may still exist.
func (s Instance) Status() (InstancePhase, string) {
	if s.State == InstanceEnded {
		return s.endedStatus()
	}

	switch {
	case s.State != InstanceClaimed:
		return InstancePhaseWaiting, ""
	case !s.StopRequestedAt.IsZero():
		return InstancePhaseStopping, s.StopReason
	case s.Outcome != "":
		return InstancePhaseStopping, s.Reason
	case s.StartedAt.IsZero():
		return InstancePhaseProvisioning, ""
	default:
		return InstancePhaseRunning, ""
	}
}

// endedStatus is the status of an ended instance, which always has an outcome.
func (s Instance) endedStatus() (InstancePhase, string) {
	phase := map[Outcome]InstancePhase{
		OutcomeSucceeded: InstancePhaseSucceeded,
		OutcomeFailed:    InstancePhaseFailed,
		// Nobody knows that the command of a stopped one succeeded.
		OutcomeStopped: InstancePhaseFailed,
		OutcomeLost:    InstancePhaseLost,
	}[s.Outcome]

	if s.Outcome == OutcomeStopped {
		return phase, cmp.Or(s.StopReason, s.Reason)
	}

	return phase, s.Reason
}

// NotStartedReason is the reason of an end whose virtual machine never got to
// the point where a command may run.
const NotStartedReason = "not-started"

// The reasons of a boot that failed before a command could run.
const (
	BootFailedReason = "boot-failed"
	ImageReason      = "image-not-ready"
	// InputReason is that of an instance whose input the server no longer has.
	InputReason = "input-unavailable"
)

// ExpiredReason is the reason of an end at the workload's time to live.
const ExpiredReason = "ttl-expired"

// Expired says which limit of an instance is over at now: its deadline, or its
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

// Folder is what a worker's records say about one instance of a workload from the
// server.
type Folder struct {
	// Dir has the records.
	Dir, WorkloadID, InstanceID string
	Reservation                 int64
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
	// Answer is the server's last word about the instance. It's empty until then.
	Answer string
	// Cause is the host's reason to end the instance. It's nil without one.
	Cause *Cause
	// Unclaimed says that the intent to claim is stored, and no answer to the
	// claim is. Only the same claim again says what stands.
	Unclaimed bool
	// Claimed says that a receipt is stored, which alone allows a boot.
	Claimed bool
	// Unbooted says that the instance is claimed and no boot of it has begun.
	Unbooted bool
	// Deadline is when the command has to end, and ExpiresAt when the workload's
	// time to live ends. Both are of the stored receipt, and zero without a limit.
	Deadline, ExpiresAt time.Time
	// StdinContent is the stored input that the receipt names, or nil, and
	// HasInput says that the folder has all of it.
	StdinContent *ContentRef
	HasInput     bool
}

// Cause is why the host ends an instance, such as a stop. The first one that the
// host has stored stays.
type Cause struct {
	Reason string
	At     time.Time
	// Grace is the time between TERM and KILL of the main process.
	Grace time.Duration
}

// Folders is one look at the folders of the workloads from the server.
type Folders struct {
	Instances []Folder
	// Unread says which folders and records are no evidence, with their paths.
	// With one of them, Instances may lack an instance.
	Unread []error
}

// Listed says whether reports still have the instance. It leaves them once the
// server has had its last word and the virtual machine is gone.
func (f Folder) Listed() bool { return !f.Gone || f.Answer == "" }

// Waits says whether the folder still needs its claim answered or its boot.
func (f Folder) Waits() bool { return f.Unclaimed || f.Unbooted && f.Cause == nil }

// NeedsInput says that the instance can't boot until the worker has fetched its input.
func (f Folder) NeedsInput() bool {
	return f.Unbooted && f.StdinContent != nil && !f.HasInput && f.Cause == nil
}

// TakesRoom says whether an instance still occupies the worker's slot.
func (f Folder) TakesRoom() bool { return !f.Gone || f.Answer == "" && f.Waits() }

// RecordedEnd says whether the supervisor recorded an end, including a loss.
func (f Folder) RecordedEnd() bool { return f.ExitCode != nil || !f.FinishedAt.IsZero() }

// Overdue says which limit of an instance that can still run has passed.
func (f Folder) Overdue(now time.Time) string {
	if f.Cause != nil || f.RecordedEnd() || f.Answer != "" || !f.Held && !f.Unbooted {
		return ""
	}

	return Expired(now, f.Deadline, f.ExpiresAt)
}

// Entry is the instance as a report has it.
func (f Folder) Entry() InstanceReport {
	phase := PhasePreparing

	switch {
	case f.Cause != nil || f.RecordedEnd():
		phase = PhaseEnding
	case f.Unclaimed:
	case f.Unbooted:
		phase = PhaseStarting
	case !f.Held:
		phase = PhaseEnding
	case !f.StartedAt.IsZero():
		phase = PhaseRunning
	case f.Marker || f.Claimed:
		phase = PhaseStarting
	}

	return InstanceReport{
		ID: f.InstanceID, Reservation: f.Reservation, Phase: phase, StartedAt: f.StartedAt,
		Progress: nil,
	}
}

// Result is how the instance ran. It's false until that's decided: the main process
// has ended, or the virtual machine is gone.
func (f Folder) Result() (Result, bool) {
	var result Result

	if !f.RecordedEnd() && (!f.Gone || f.Waits()) {
		return result, false
	}

	result.ExitCode = f.ExitCode
	result.StartedAt, result.FinishedAt = f.StartedAt, f.FinishedAt

	switch {
	case f.causePrecedesEnd():
		result.ExitCode, result.Reason = nil, f.Cause.Reason
	case f.ExitCode != nil:
	case f.Marker || f.RecordedEnd():
		result.Reason = LostReason
	default:
		result.Reason = NotStartedReason
	}

	return result, true
}

func (f Folder) causePrecedesEnd() bool {
	// A stop request does not settle whether the marked command ran.
	if f.Marker && f.StartedAt.IsZero() && !f.RecordedEnd() {
		return false
	}

	return f.Cause != nil && (f.FinishedAt.IsZero() || !f.FinishedAt.Before(f.Cause.At))
}

// Preparation is what a worker needs to prepare an instance before it claims it. It
// has no command, environment, input, folder or credential.
type Preparation struct {
	// WorkloadID is the workload that owns the instance.
	WorkloadID string
	// Image is the reference as the workload's caller wrote it, and ImageDigest
	// what it has to resolve to.
	Image, ImageDigest string
	VCPUs              int
	// Memory is the size of the guest with its unit, as in 8GiB.
	Memory string
	// WorkspaceBytes and ScratchBytes are the sizes of the writable disks. The
	// server's store leaves them zero, and its answer has the sizes of every workload.
	WorkspaceBytes, ScratchBytes int64
}

// Refusal is a worker's word that it doesn't take a reserved instance.
type Refusal struct {
	Claim

	Reason, Message string
}

// Answer is what the server says to a report.
type Answer struct {
	// Replaced says that a newer report has taken this one's place. The answer
	// then says nothing, and the worker leaves its stored control number.
	Replaced bool
	// Control is the newest control number of the worker.
	Control int64
	Stops   []Stop
	// Reserved stays in each answer until the instances are claimed or withdrawn.
	Reserved []Offer
}

// Offer is an instance that the worker must prepare and claim.
type Offer struct {
	InstanceID  string
	Reservation int64
	// Number is the reservation's place in the worker's control sequence.
	Number int64
}

// Stop tells a worker to stop one instance with one reservation.
type Stop struct {
	InstanceID  string
	Reservation int64
	// Number is the stop's control number. It's zero for an instance that the server
	// doesn't know.
	Number int64
	Reason string
	Grace  time.Duration
	// Unknown says that the server doesn't know of this instance and reservation.
	Unknown bool
}

// NewSince says whether a reservation or stop follows the worker's known control number.
func (a Answer) NewSince(control int64) bool {
	for _, offer := range a.Reserved {
		if offer.Number > control {
			return true
		}
	}

	for _, stop := range a.Stops {
		if stop.Number > control {
			return true
		}
	}

	return false
}

// The time between TERM and KILL at a stop, without one of the request's own,
// and at most.
const (
	DefaultTerminationGrace = 10 * time.Second
	MaxTerminationGrace     = time.Minute
)

// Notice says that a worker has a reservation or stop to learn of. The zero value means
// that it has none.
type Notice struct {
	WorkerID string
	// Number is the message's place in the worker's control sequence.
	Number int64
}

// The limits on an instance whose worker goes silent or gets no further.
const (
	// PrepareLimit is how long a preparation may get no further, also before
	// the worker has listed it at all.
	PrepareLimit = 2 * time.Minute
	// UnreachableAfter is how long a worker may go without a report before a
	// instance that it has claimed shows as unreachable.
	UnreachableAfter = time.Minute
)

// Unreachable says whether the worker of a claimed instance has been silent for
// longer than [UnreachableAfter] at now. Nothing stores it.
func (s Instance) Unreachable(now time.Time) bool {
	return s.State == InstanceClaimed && !s.WorkerReportedAt.IsZero() &&
		now.Sub(s.WorkerReportedAt) > UnreachableAfter
}

// Reservation is what the server knows of one that no worker has claimed.
type Reservation struct {
	ReservedAt, ReportedAt time.Time
	// ProgressedAt is when the preparation last got further. It's zero while the
	// worker's reports haven't listed the instance.
	ProgressedAt time.Time
}

// Verdict says what becomes of a reservation.
type Verdict int

// Only Keeps leaves the reservation as it is.
const (
	Keeps Verdict = iota
	// Silent is a worker that hasn't reported for [Silence].
	Silent
	// Unlisted is a worker that reports and hasn't listed the instance.
	Unlisted
	// Stalled is a preparation that got no further.
	Stalled
)

// Judge says what becomes of the reservation at now. watching is since when the
// server has judged: what happened before counts as if it happened then, so
// that a server that was down takes back nothing before a worker had the time
// to report.
func (r Reservation) Judge(now, watching time.Time) Verdict {
	since := func(instant time.Time) time.Duration {
		if instant.Before(watching) {
			instant = watching
		}

		return now.Sub(instant)
	}

	switch {
	case since(r.ReportedAt) > Silence:
		return Silent
	case r.ProgressedAt.IsZero() && since(r.ReservedAt) >= PrepareLimit:
		return Unlisted
	case !r.ProgressedAt.IsZero() && since(r.ProgressedAt) >= PrepareLimit:
		return Stalled
	default:
		return Keeps
	}
}

// Vouched is what a token of an instance names.
type Vouched struct {
	WorkloadID string
	// Number is the instance's place among those of its workload, from 1.
	Number int64
}

// CurrentInstance is the instance that the workload and the number of a token name.
type CurrentInstance struct {
	ID, ProjectID string
}
