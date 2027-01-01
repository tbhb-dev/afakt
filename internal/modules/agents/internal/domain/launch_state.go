// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"errors"
	"strings"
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
	Stop                 // Stop the workload's instance, because its time is over.
	Finish               // Record the result.
)

// Next says what to do at now about a launch and the instance of its workload. The server
// first saw the outcome of the instance at outcomeSeen, which counts only with an outcome.
func Next(
	record agents.LaunchRecord, instance workloads.Instance, outcomeSeen, now time.Time,
) Action {
	switch {
	case instance.State == workloads.InstanceEnded:
		return Finish
	case instance.Outcome != "":
		// The main process ended, and its worker has yet to confirm the removal.
		return after(now, outcomeSeen.Add(agents.CleanupLimit), Finish)
	case now.Before(deadline(record, instance)):
		return Wait
	case instance.StopRequestedAt.IsZero():
		return Stop
	default:
		return after(now, instance.StopRequestedAt.Add(agents.CleanupLimit), Finish)
	}
}

// after returns action from limit on, and Wait before it.
func after(now, limit time.Time, action Action) Action {
	if now.Before(limit) {
		return Wait
	}

	return action
}

// deadline is when an instance has to be claimed, or, once it is, when its work has to end.
func deadline(record agents.LaunchRecord, instance workloads.Instance) time.Time {
	if instance.ClaimedAt.IsZero() {
		return record.CreatedAt.Add(agents.TakeLimit)
	}

	return instance.ClaimedAt.Add(record.Launch.Work())
}

// Conclude is the result of a launch whose instance ended, or that the server waits for no
// longer. Said is what the instance's output says, and missing is that some of its standard
// output never reached the server.
func Conclude(
	record agents.LaunchRecord, instance workloads.Instance, said Report, missing bool,
) agents.Result {
	result := agents.Result{
		LaunchID: record.Launch.LaunchID, Worker: "", WorkloadID: record.WorkloadID,
		Outcome: "", ExitCode: instance.ExitCode, Stdout: said.Stdout, Stderr: said.Stderr,
		Reason: "",
	}

	if !instance.ClaimedAt.IsZero() {
		result.Worker = instance.WorkerID
	}

	ended := instance.State == workloads.InstanceEnded
	// Whether the harness did its part, also if its workload isn't gone yet.
	succeeded := false

	if instance.ExitCode != nil {
		result.Outcome, result.Reason = judged(*instance.ExitCode, said, ended, missing)
		harness, _ := judged(*instance.ExitCode, said, true, missing)
		succeeded = harness == agents.Succeeded
	} else {
		result.Outcome, result.Reason = withoutStatus(record, instance)
	}

	// A workspace of a launch is always a repository.
	if record.Launch.Workspace != nil && result.Outcome != agents.Lost {
		addPatch(&result, instance, succeeded)
	}

	if !ended && (result.Outcome == agents.TimedOut || result.Outcome == agents.Lost ||
		result.Reason == PatchMissing) {
		result.Reason += MayStillRun
	}

	return result
}

// addPatch puts what became of the patch into the result of a run on a repository. No
// patch is final before the instance has ended. A harness that succeeded has failed
// without a whole patch.
func addPatch(result *agents.Result, instance workloads.Instance, succeeded bool) {
	var patch workloads.InstancePatch
	if instance.State == workloads.InstanceEnded {
		patch = instance.Patch
	}

	result.Patch = patch.Stored

	switch {
	case !succeeded || patch.Stored != nil:
	case patch.Failure == workloads.PatchTooLarge:
		result.Outcome, result.Reason = agents.Failed, PatchTooLarge
	default:
		result.Outcome, result.Reason = agents.Failed, PatchMissing
	}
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
		return agents.Failed, OutputMissing
	case said.Unfinished:
		return agents.Failed, HarnessFailed
	case strings.TrimSpace(said.Stdout) == "":
		return agents.Failed, AnswerMissing
	default:
		return agents.Succeeded, ""
	}
}

// withoutStatus is for a launch whose harness gave no exit status.
func withoutStatus(
	record agents.LaunchRecord,
	instance workloads.Instance,
) (agents.Outcome, string) {
	claimed := !instance.ClaimedAt.IsZero()
	overtime := !instance.StopRequestedAt.IsZero() &&
		!instance.StopRequestedAt.Before(deadline(record, instance))
	// Without an end or an outcome, only the launch's time limit ends the wait.
	unanswered := instance.State != workloads.InstanceEnded && instance.Outcome == ""

	switch {
	case overtime || unanswered:
		return timedOut(claimed)
	case !claimed:
		return agents.Failed, WorkloadNotStarted
	}

	return claimedWithoutStatus(instance.Reason)
}

// timedOut is for a launch whose time was over, before or after a claim.
func timedOut(claimed bool) (agents.Outcome, string) {
	if claimed {
		return agents.TimedOut, TimeLimitReached
	}

	return agents.TimedOut, NotTaken
}

// claimedWithoutStatus is for a claimed instance that ended for reason.
func claimedWithoutStatus(reason string) (agents.Outcome, string) {
	switch reason {
	case workloads.NotStartedReason, workloads.BootFailedReason, workloads.ImageReason,
		workloads.InputReason:
		return agents.Failed, WorkloadNotStarted
	case workloads.RepositoryRefusedReason, workloads.RefNotFoundReason,
		workloads.BranchNotFoundReason, workloads.CommitNotFoundReason,
		workloads.WorkspaceFullReason:
		// The workspace didn't get its files, and the workload says which part failed.
		return agents.Failed, reason
	case workloads.DeadlineReason, workloads.ExpiredReason:
		return agents.TimedOut, TimeLimitReached
	default:
		return agents.Lost, ExitUnknown
	}
}

// Refusal is the reason and explanation of a launch whose workload can't be created
// because of what it asks, or nothing for an error that another try may get past.
// The explanation has only fixed words and image.
func Refusal(image string, err error) (string, string) {
	const store = "afakt-next secret create github-packages-token NAME"

	switch {
	case errors.Is(err, workloads.ErrNoImageToken):
		return ImageAccessMissing,
			"the server has no usable GitHub packages token to download " + image +
				". Store one with " + store
	case errors.Is(err, workloads.ErrImageRefused):
		return ImageAccessRefused,
			"the registry refuses the server's GitHub packages token for " + image +
				". Store a token that can read the package with " + store
	case errors.Is(err, workloads.ErrImageNotFound):
		return ImageNotFound,
			"the registry doesn't have " + image + ". Give the digest of a published image"
	case errors.Is(err, workloads.ErrImageProcessor):
		return ImageProcessorMismatch,
			image + " has no build for the processor of any worker. " +
				"Use an image with a build for the workers' processor"
	case errors.Is(err, workloads.ErrInvalidWorkload),
		errors.Is(err, workloads.ErrImageNotResolved),
		errors.Is(err, workloads.ErrWorkloadNameInUse),
		errors.Is(err, workloads.ErrWorkloadRequestConflict):
		return WorkloadNotStarted, ""
	default:
		return "", ""
	}
}
