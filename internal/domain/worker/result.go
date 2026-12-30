// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"errors"
	"time"
)

// ErrClaimRefused means that the sender doesn't hold the claim of this start.
var ErrClaimRefused = errors.New("the worker doesn't hold this start's claim")

// Claim names a claimed start and who may say what became of it.
type Claim struct {
	StartID, WorkerID string
	// Run is the current one of the worker's program.
	Run, Reservation uint64
}

// The reasons for an end that the host saw. Each counts in place of the exit
// code that the guest may give.
const (
	DeadlineReason = "deadline-exceeded"
	StoppedReason  = "stopped"
	LostReason     = "lost"
)

// The outcomes of a start, as the server stores them.
const (
	Succeeded = "succeeded"
	Failed    = "failed"
	Stopped   = "stopped"
	Lost      = "lost"
)

// Result is how one start ran. A missing time is zero.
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

// OutcomeReport says how the main process of a claimed start ended, while its
// virtual machine may still exist.
type OutcomeReport struct {
	Claim

	Result Result
}

// EndReport says that the virtual machine of a claimed start is gone.
type EndReport struct {
	Claim

	Result Result
	// CreationMarker says whether the worker had a marker for the creation of the
	// virtual machine. Only this proves later that a command never ran.
	CreationMarker bool
}

// MissingOutput says whether something of an output stream is gone for good at
// the end of its start. previous and reported are what the server knew and what
// the end says. complete is up to where the stream is stored, and expected is
// the size that it should have.
func MissingOutput(previous, reported bool, complete, expected int64) bool {
	return previous || reported || complete < expected
}

// Verdict returns the outcome of a result, and the exit code that stands.
func (r Result) Verdict() (string, *int) {
	switch {
	case r.Reason == StoppedReason:
		return Stopped, nil
	case r.Reason == LostReason:
		return Lost, nil
	case r.Reason == DeadlineReason, r.Reason == ExpiredReason:
		return Failed, nil
	case r.Reason == "" && r.ExitCode != nil && *r.ExitCode == 0:
		return Succeeded, r.ExitCode
	default:
		return Failed, r.ExitCode
	}
}
