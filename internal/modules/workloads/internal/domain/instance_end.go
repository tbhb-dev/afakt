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

// Ending is why an instance ends. Make one with [StopUnclaimed], [FailUnclaimed],
// [Lost] or [Confirmed].
type Ending struct {
	kind    endKind
	outcome workloads.Outcome
	reason  string
	stop    *time.Duration // The grace of the stop that ends it, if one does.
	result  workloads.Result
	marker  bool
}

// StopUnclaimed ends an instance that no worker has claimed, because somebody stops
// it. No virtual machine can exist for it, so its output is empty.
func StopUnclaimed(grace time.Duration) Ending {
	ending := unclaimed(workloads.OutcomeStopped, "")
	ending.stop = &grace

	return ending
}

// FailUnclaimed ends an instance that no worker has claimed as failed for this
// reason. Its output is empty too.
func FailUnclaimed(reason string) Ending {
	return unclaimed(workloads.OutcomeFailed, reason)
}

// Lost ends a claimed instance that its worker no longer has. Nobody learns whether
// the command ran, and what a stream still waited for is missing. The reason, if
// there is one, counts only with a new outcome. No file is deleted.
func Lost(reason string) Ending {
	ending := unclaimed(workloads.OutcomeLost, reason)
	ending.kind = endLost

	return ending
}

// Confirmed ends a claimed instance whose worker says that its virtual machine is gone.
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

// End is the one way to end an instance. It returns the instance as it is at its end,
// with both output streams sealed, which also gives its room back. It's false
// for an instance that has ended, and for a lost one that isn't claimed. An outcome
// that's already known stays.
func End(instance InstanceRecord, ending Ending, now time.Time) (InstanceRecord, bool) {
	if instance.State == workloads.InstanceEnded ||
		ending.kind == endLost && instance.State != workloads.InstanceClaimed {
		return instance, false
	}

	after := instance
	after.State, after.EndedAt = workloads.InstanceEnded, now

	if ending.kind == endConfirmed {
		closeClaimed(&after, ending)
	} else {
		endWithout(&after, ending)
	}

	if ending.stop != nil {
		after.StopRequestedAt, after.StopReason, after.Grace = now, RequestedStop, ending.stop
	}

	after.OutputMissing = instance.OutputMissing || after.Stdout.Missing || after.Stderr.Missing

	return after, true
}

// closeClaimed ends an instance with what its worker saw of it.
func closeClaimed(instance *InstanceRecord, ending Ending) {
	if instance.Outcome == "" {
		setOutcome(instance, ending.result)
	}

	setTimes(instance, ending.result)
	instance.CreationMarker = &ending.marker
	instance.Stdout = closeStream(instance.Stdout, ending.result.Stdout)
	instance.Stderr = closeStream(instance.Stderr, ending.result.Stderr)
}

// endWithout ends an instance that no worker has said anything about.
func endWithout(instance *InstanceRecord, ending Ending) {
	if instance.Outcome == "" {
		instance.Outcome, instance.Reason = ending.outcome, ending.reason
	}

	if ending.kind == endLost {
		instance.Stdout, instance.Stderr = breakStream(
			instance.Stdout,
		), breakStream(
			instance.Stderr,
		)

		return
	}

	instance.CreationMarker = &ending.marker
	instance.Stdout, instance.Stderr = emptyStream(instance.Stdout), emptyStream(instance.Stderr)
}

// RecordOutcome returns the instance with how its main process ended. The instance
// stays claimed and keeps its room, because its virtual machine may still exist.
// It's false for an instance that has ended or has an outcome: the first one stays.
func RecordOutcome(instance InstanceRecord, result workloads.Result) (InstanceRecord, bool) {
	if instance.State == workloads.InstanceEnded || instance.Outcome != "" {
		return instance, false
	}

	after := instance
	setOutcome(&after, result)
	setTimes(&after, result)
	after.Stdout = expectStream(instance.Stdout, result.Stdout)
	after.Stderr = expectStream(instance.Stderr, result.Stderr)
	after.OutputMissing = instance.OutputMissing || result.Stdout.Missing || result.Stderr.Missing

	return after, true
}

func setOutcome(instance *InstanceRecord, result workloads.Result) {
	outcome, exitCode := result.Verdict()
	instance.Outcome, instance.Reason, instance.ExitCode = workloads.Outcome(
		outcome,
	), result.Reason, exitCode
}

// setTimes keeps each time that the instance already has.
func setTimes(instance *InstanceRecord, result workloads.Result) {
	if instance.StartedAt.IsZero() {
		instance.StartedAt = result.StartedAt
	}

	if instance.FinishedAt.IsZero() {
		instance.FinishedAt = result.FinishedAt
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
