// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"time"
)

// Receipt is the server's answer to a claim, which lets the worker boot the
// instance. A repeated claim gets the same one. Only Stopped can change, from false
// to true.
type Receipt struct {
	// Control is the claim's number in the worker's sequence of reservations, claims and stops.
	Control int64
	// Run is the one of the worker's program that claimed.
	Run       int64
	ClaimedAt time.Time
	// Deadline is when the command has to end. It's zero without a limit.
	Deadline time.Time
	// ExpiresAt is when the workload's time to live ends. It's zero without one.
	ExpiresAt time.Time
	// Stopped says that somebody has stopped the instance since.
	Stopped bool
	// Command is the argument vector of the instance's main process.
	Command    []string
	LLMProfile string
	// Workspace is where the workspace's files come from. Nil starts empty.
	Workspace *JobWorkspace
	// Stdin keeps the main process's standard input open. It excludes StdinContent.
	Stdin bool
	// StdinContent is the stored input of the main process, or nil.
	StdinContent *ContentRef
}

// Disposition is what stands for an instance that has ended.
type Disposition struct{ Outcome, Reason string }

// ClaimAnswer has a receipt, or the disposition of an instance that has ended and
// that nobody may boot.
type ClaimAnswer struct {
	Receipt Receipt
	Ended   *Disposition
}

// Intent is what a worker stores about an instance before it claims it: who claims
// which reservation, and what the preparation said the instance needs. The run of a
// claim is the one of the moment, so the intent doesn't keep it.
type Intent struct {
	Claim
	Preparation
}

// Claim names a claimed instance and who may say what became of it.
type Claim struct {
	InstanceID, WorkerID string
	// Run is the current one of the worker's program.
	Run, Reservation int64
}

// The reasons for an end that the host saw. Each counts in place of the exit
// code that the guest may give.
const (
	DeadlineReason = "deadline-exceeded"
	StoppedReason  = "stopped"
	LostReason     = "lost"
)

// The outcomes of an instance, as the server stores them.
const (
	ResultSucceeded = "succeeded"
	ResultFailed    = "failed"
	ResultStopped   = "stopped"
	ResultLost      = "lost"
)

// Result is how one instance ran. A missing time is zero.
type Result struct {
	// ExitCode is nil if there's none, and Reason then says why.
	ExitCode              *int
	Reason                string
	StartedAt, FinishedAt time.Time
	Stdout, Stderr        ResultStream
}

// ResultStream is what the server should have of one output stream.
type ResultStream struct {
	Size    int64
	Missing bool
}

// OutcomeReport says how the main process of a claimed instance ended, while its
// virtual machine may still exist.
type OutcomeReport struct {
	Claim

	Result Result
}

// EndReport says that the virtual machine of a claimed instance is gone.
type EndReport struct {
	Claim

	Result Result
	// CreationMarker says whether the worker had a marker for the creation of the
	// virtual machine. Only this proves later that a command never ran.
	CreationMarker bool
	// PatchFailure says why the worker couldn't store the workspace patch, if it
	// couldn't. Empty means none was reported.
	//exhaustruct:optional
	PatchFailure PatchFailure
}

// Verdict returns the outcome of a result, and the exit code that stands.
func (r Result) Verdict() (string, *int) {
	switch {
	case r.Reason == StoppedReason:
		return ResultStopped, nil
	case r.Reason == LostReason:
		return ResultLost, nil
	case r.Reason == DeadlineReason:
		return ResultFailed, nil
	case r.Reason == "" && r.ExitCode != nil && *r.ExitCode == 0:
		return ResultSucceeded, r.ExitCode
	default:
		return ResultFailed, r.ExitCode
	}
}
