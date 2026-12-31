// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// LaunchWorkflow is the type of the workflow that follows one launch.
const LaunchWorkflow = "AgentLaunch"

// WorkflowID is the ID of the workflow of a launch.
func WorkflowID(launchID string) string { return "agent-launch/" + launchID }

// Action is what the server does next about a launch that has a workload.
type Action int

// The actions on a launch.
const (
	Wait   Action = iota // Look again later.
	Stop                 // Stop the workload's start, because its time is over.
	Finish               // Record the result.
)

// Next says what to do at now about a launch and the start of its workload. The server
// first saw the outcome of the start at outcomeSeen, which counts only with an outcome.
func Next(
	record agents.LaunchRecord, start workloads.Start, outcomeSeen, now time.Time,
) Action {
	switch {
	case start.State == workloads.StartEnded:
		return Finish
	case start.Outcome != "":
		// The main process ended, and its worker has yet to confirm the removal.
		return after(now, outcomeSeen.Add(agents.CleanupLimit), Finish)
	case now.Before(deadline(record, start)):
		return Wait
	case start.StopRequestedAt.IsZero():
		return Stop
	default:
		return after(now, start.StopRequestedAt.Add(agents.CleanupLimit), Finish)
	}
}

// after returns action from limit on, and Wait before it.
func after(now, limit time.Time, action Action) Action {
	if now.Before(limit) {
		return Wait
	}

	return action
}

// deadline is when a start has to be claimed, or, once it is, when its work has to end.
func deadline(record agents.LaunchRecord, start workloads.Start) time.Time {
	if start.ClaimedAt.IsZero() {
		return record.CreatedAt.Add(agents.TakeLimit)
	}

	return start.ClaimedAt.Add(record.Launch.Work())
}

// Conclude is the result of a launch whose start ended, or that the server waits for no
// longer. Said is what the start's output says, and missing is that some of its standard
// output never reached the server.
func Conclude(
	record agents.LaunchRecord, start workloads.Start, said Report, missing bool,
) agents.Result {
	result := agents.Result{
		LaunchID: record.Launch.LaunchID, Worker: "", WorkloadID: record.WorkloadID,
		Outcome: "", ExitCode: start.ExitCode, Stdout: said.Stdout, Stderr: said.Stderr,
		Reason: "",
	}

	if !start.ClaimedAt.IsZero() {
		result.Worker = start.WorkerID
	}

	ended := start.State == workloads.StartEnded

	if start.ExitCode != nil {
		result.Outcome, result.Reason = judged(*start.ExitCode, said, ended, missing)
	} else {
		result.Outcome, result.Reason = withoutStatus(record, start)
	}

	if !ended && (result.Outcome == agents.TimedOut || result.Outcome == agents.Lost) {
		result.Reason += MayStillRun
	}

	return result
}

// judged is the outcome of a run whose harness gave an exit status.
func judged(code int, said Report, ended, missing bool) (agents.Outcome, string) {
	switch {
	case said.Truncated:
		return agents.Failed, OutputTooLarge
	case !ended:
		return agents.Failed, WorkloadNotRemoved
	case code != 0:
		return agents.Failed, HarnessFailed
	case missing:
		return agents.Lost, OutputMissing
	case said.Unfinished:
		return agents.Failed, HarnessFailed
	default:
		return agents.Succeeded, ""
	}
}

// withoutStatus is for a launch whose harness gave no exit status.
func withoutStatus(record agents.LaunchRecord, start workloads.Start) (agents.Outcome, string) {
	claimed := !start.ClaimedAt.IsZero()
	overtime := !start.StopRequestedAt.IsZero() &&
		!start.StopRequestedAt.Before(deadline(record, start))
	// Without an end or an outcome, only the launch's time limit ends the wait.
	unanswered := start.State != workloads.StartEnded && start.Outcome == ""

	switch {
	case overtime || unanswered:
		return timedOut(claimed)
	case !claimed:
		return agents.Failed, WorkloadNotStarted
	}

	return claimedWithoutStatus(start.Reason)
}

// timedOut is for a launch whose time was over, before or after a claim.
func timedOut(claimed bool) (agents.Outcome, string) {
	if claimed {
		return agents.TimedOut, TimeLimitReached
	}

	return agents.TimedOut, NotTaken
}

// claimedWithoutStatus is for a claimed start that ended for reason.
func claimedWithoutStatus(reason string) (agents.Outcome, string) {
	switch reason {
	case workloads.NotStartedReason, workloads.BootFailedReason, workloads.ImageReason,
		workloads.InputReason:
		return agents.Failed, WorkloadNotStarted
	case workloads.DeadlineReason, workloads.ExpiredReason:
		return agents.TimedOut, TimeLimitReached
	default:
		return agents.Lost, ExitUnknown
	}
}

// Refusal is the reason of a launch whose workload can't be created because of what it
// asks, or nothing for an error that another try may get past.
func Refusal(err error) string {
	switch {
	case errors.Is(err, agents.ErrWorkloadInputUnsupported):
		return InputUnsupported
	case errors.Is(err, workloads.ErrInvalidWorkload),
		errors.Is(err, workloads.ErrImageNotResolved),
		errors.Is(err, workloads.ErrWorkloadNameInUse),
		errors.Is(err, workloads.ErrWorkloadRequestConflict):
		return WorkloadNotStarted
	default:
		return ""
	}
}
