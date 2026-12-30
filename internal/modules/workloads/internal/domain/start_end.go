// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

type endKind int

const (
	endUnclaimed endKind = iota
	endLost
	endConfirmed
)

// Ending is why a start ends. Make one with [StopUnclaimed], [FailUnclaimed],
// [Lost] or [Confirmed].
type Ending struct {
	kind    endKind
	outcome workloads.Outcome
	reason  string
	stop    *time.Duration // The grace of the stop that ends it, if one does.
	result  workloads.Result
	marker  bool
}

// StopUnclaimed ends a start that no worker has claimed, because somebody stops
// it. No virtual machine can exist for it, so its output is empty.
func StopUnclaimed(grace time.Duration) Ending {
	ending := unclaimed(workloads.OutcomeStopped, "")
	ending.stop = &grace

	return ending
}

// FailUnclaimed ends a start that no worker has claimed as failed for this
// reason. Its output is empty too.
func FailUnclaimed(reason string) Ending {
	return unclaimed(workloads.OutcomeFailed, reason)
}

// Lost ends a claimed start that its worker no longer has. Nobody learns whether
// the command ran, and what a stream still waited for is missing. The reason, if
// there is one, counts only with a new outcome. No file is deleted.
func Lost(reason string) Ending {
	ending := unclaimed(workloads.OutcomeLost, reason)
	ending.kind = endLost

	return ending
}

// Confirmed ends a claimed start whose worker says that its virtual machine is gone.
func Confirmed(result workloads.Result, creationMarker bool) Ending {
	ending := unclaimed("", "")
	ending.kind, ending.result, ending.marker = endConfirmed, result, creationMarker

	return ending
}

func unclaimed(outcome workloads.Outcome, reason string) Ending {
	var result workloads.Result

	return Ending{
		kind: endUnclaimed, outcome: outcome, reason: reason, stop: nil, result: result,
		marker: false,
	}
}

// End is the one way to end a start. It returns the start as it is at its end,
// with both output streams sealed, which also gives its room back. It's false
// for a start that has ended, and for a lost one that isn't claimed. An outcome
// that's already known stays.
func End(start StartRecord, ending Ending, now time.Time) (StartRecord, bool) {
	if start.State == workloads.StartEnded ||
		ending.kind == endLost && start.State != workloads.StartClaimed {
		return start, false
	}

	after := start
	after.State, after.EndedAt = workloads.StartEnded, now

	if ending.kind == endConfirmed {
		closeClaimed(&after, ending)
	} else {
		endWithout(&after, ending)
	}

	if ending.stop != nil {
		after.StopRequestedAt, after.StopReason, after.Grace = now, RequestedStop, ending.stop
	}

	after.OutputMissing = start.OutputMissing || after.Stdout.Missing || after.Stderr.Missing

	return after, true
}

// closeClaimed ends a start with what its worker saw of it.
func closeClaimed(start *StartRecord, ending Ending) {
	if start.Outcome == "" {
		setOutcome(start, ending.result)
	}

	setTimes(start, ending.result)
	start.CreationMarker = &ending.marker
	start.Stdout = closeStream(start.Stdout, ending.result.Stdout)
	start.Stderr = closeStream(start.Stderr, ending.result.Stderr)
}

// endWithout ends a start that no worker has said anything about.
func endWithout(start *StartRecord, ending Ending) {
	if start.Outcome == "" {
		start.Outcome, start.Reason = ending.outcome, ending.reason
	}

	if ending.kind == endLost {
		start.Stdout, start.Stderr = breakStream(start.Stdout), breakStream(start.Stderr)

		return
	}

	start.CreationMarker = &ending.marker
	start.Stdout, start.Stderr = emptyStream(start.Stdout), emptyStream(start.Stderr)
}

// RecordOutcome returns the start with how its main process ended. The start
// stays claimed and keeps its room, because its virtual machine may still exist.
// It's false for a start that has ended or has an outcome: the first one stays.
func RecordOutcome(start StartRecord, result workloads.Result) (StartRecord, bool) {
	if start.State == workloads.StartEnded || start.Outcome != "" {
		return start, false
	}

	after := start
	setOutcome(&after, result)
	setTimes(&after, result)
	after.Stdout = expectStream(start.Stdout, result.Stdout)
	after.Stderr = expectStream(start.Stderr, result.Stderr)
	after.OutputMissing = start.OutputMissing || result.Stdout.Missing || result.Stderr.Missing

	return after, true
}

func setOutcome(start *StartRecord, result workloads.Result) {
	outcome, exitCode := result.Verdict()
	start.Outcome, start.Reason, start.ExitCode = workloads.Outcome(
		outcome,
	), result.Reason, exitCode
}

// setTimes keeps each time that the start already has.
func setTimes(start *StartRecord, result workloads.Result) {
	if start.StartedAt.IsZero() {
		start.StartedAt = result.StartedAt
	}

	if start.FinishedAt.IsZero() {
		start.FinishedAt = result.FinishedAt
	}
}

// expectStream records the size that a stream should have, and what the worker
// says is missing.
func expectStream(stream workloads.Output, reported workloads.ResultStream) workloads.Output {
	stream.Expected = &reported.Size
	stream.Missing = stream.Missing || reported.Missing

	return stream
}

// closeStream seals a stream at a confirmed end. It works out whether something
// is missing, and doesn't take the worker's word that nothing is. An earlier
// outcome can count more bytes than the end does.
func closeStream(stream workloads.Output, reported workloads.ResultStream) workloads.Output {
	size := reported.Size
	if stream.Expected != nil {
		size = max(*stream.Expected, size)
	}

	stream.Missing = MissingOutput(stream.Missing, reported.Missing, stream.Size, size)
	stream.Expected, stream.Sealed = &size, true

	return stream
}

// breakStream seals a stream that's still open, as one that misses something.
func breakStream(stream workloads.Output) workloads.Output {
	if !stream.Sealed {
		stream.Missing, stream.Sealed = true, true
	}

	return stream
}

func emptyStream(stream workloads.Output) workloads.Output {
	var size int64

	stream.Expected, stream.Missing, stream.Sealed = &size, false, true

	return stream
}
