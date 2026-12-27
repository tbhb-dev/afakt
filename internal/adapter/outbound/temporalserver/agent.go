// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AgentStarter submits agent launches to the configured Temporal namespace, and reads
// their results.
type AgentStarter struct{ Client client.Client }

var (
	_ error = (*serviceerror.DeadlineExceeded)(nil)
	_ error = (*serviceerror.NotFound)(nil)
	_ error = (*temporal.ActivityError)(nil)
	_ error = (*temporal.TimeoutError)(nil)
	_ error = (*temporal.WorkflowExecutionError)(nil)
)

// Start waits for acknowledgement of one workflow ID, even if the SDK retries the RPC.
func (s AgentStarter) Start(ctx context.Context, launch workload.AgentLaunch) error {
	// A minute over the hour that AgentLauncher gives a launch to wait and run.
	const launchExecutionLimit = time.Hour + time.Minute

	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = agentWorkflowID(launch.LaunchID), "agents/"+launch.Worker
	opts.WorkflowExecutionTimeout = launchExecutionLimit
	opts.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	opts.WorkflowExecutionErrorWhenAlreadyStarted = true

	// A nil RetryPolicy disables workflow retries.
	_, err := s.Client.ExecuteWorkflow(ctx, opts, "AgentLauncher", launch)
	if err != nil {
		return fmt.Errorf("start agent workflow: %w", err)
	}

	return nil
}

func agentWorkflowID(launchID string) string { return "agent-launch/" + launchID }

// Result reads how one launch ended, and changes nothing. It waits at most two seconds,
// and returns [workload.ErrLaunchPending] if the launch still runs then.
func (s AgentStarter) Result(ctx context.Context, launchID string) (workload.AgentResult, error) {
	const wait = 2 * time.Second

	ctx, stop := context.WithTimeout(ctx, wait)
	defer stop()

	var result, none workload.AgentResult

	// Asking first tells a service that doesn't answer from a launch that runs.
	info, err := s.Client.DescribeWorkflowExecution(ctx, agentWorkflowID(launchID), "")
	if err != nil {
		return none, readError(ctx, err)
	}

	err = s.Client.GetWorkflow(ctx, agentWorkflowID(launchID), "").Get(ctx, &result)

	_, late := errors.AsType[*serviceerror.DeadlineExceeded](err)

	if info.GetWorkflowExecutionInfo().GetStatus() == enums.WORKFLOW_EXECUTION_STATUS_RUNNING &&
		(late || errors.Is(err, context.DeadlineExceeded)) {
		return none, workload.ErrLaunchPending
	}

	none.LaunchID, none.Outcome = launchID, agentrun.Lost
	none.Reason = "result-invalid-workload-may-still-run"

	_, failed := errors.AsType[*temporal.WorkflowExecutionError](err)

	switch {
	case failed:
		none.Outcome, none.Reason = s.ending(ctx, launchID, err)
	case err != nil && !errors.Is(err, converter.ErrUnableToDecode):
		return workload.AgentResult{}, readError(ctx, err)
	case err == nil && trusted(result, launchID):
		return result, nil
	}

	return none, nil
}

// unansweredError is the [workload.ErrLaunchUnavailable] of a read that Temporal
// didn't answer.
type unansweredError struct{ cause error }

func (e *unansweredError) Error() string { return "Temporal didn't answer: " + e.cause.Error() }

func (e *unansweredError) Unwrap() []error {
	return []error{workload.ErrLaunchUnavailable, e.cause}
}

// readError adds why the context ended, so that a caller who left counts as that.
func readError(ctx context.Context, err error) error {
	if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
		return workload.ErrLaunchNotFound
	}

	return &unansweredError{cause: errors.Join(err, ctx.Err())}
}

// trusted says whether a result is the launch's own, and claims success only after exit 0.
func trusted(result workload.AgentResult, launchID string) bool {
	clean := result.ExitCode != nil && *result.ExitCode == 0 && result.Reason == ""
	ended := []agentrun.Outcome{agentrun.Failed, agentrun.TimedOut, agentrun.Lost}

	return result.LaunchID == launchID &&
		(result.Outcome == agentrun.Succeeded && clean || slices.Contains(ended, result.Outcome))
}

// ending classifies a workflow that ended without a result.
func (s AgentStarter) ending(
	ctx context.Context, launchID string, err error,
) (agentrun.Outcome, string) {
	const notStarted, overran = "activity-not-started", "execution-timeout-workload-may-still-run"

	expired, timedOut := errors.AsType[*temporal.TimeoutError](err)
	_, inActivity := errors.AsType[*temporal.ActivityError](err)

	switch {
	case !timedOut:
		return agentrun.Lost, "execution-failed-workload-may-still-run"
	case expired.TimeoutType() == enums.TIMEOUT_TYPE_HEARTBEAT:
		return agentrun.Lost, "heartbeat-timeout-workload-may-still-run"
	case expired.TimeoutType() == enums.TIMEOUT_TYPE_SCHEDULE_TO_START,
		!inActivity && !s.scheduled(ctx, launchID):
		return agentrun.TimedOut, notStarted
	default:
		return agentrun.TimedOut, overran
	}
}

// scheduled says whether a worker could have got the launch's activity, from all events
// of its history. It says yes if the history can't be read.
func (s AgentStarter) scheduled(ctx context.Context, launchID string) bool {
	events := s.Client.GetWorkflowHistory(ctx, agentWorkflowID(launchID), "", false, 0)
	for events.HasNext() {
		event, err := events.Next()
		if err != nil || event.GetActivityTaskScheduledEventAttributes() != nil {
			return true
		}
	}

	return false
}
