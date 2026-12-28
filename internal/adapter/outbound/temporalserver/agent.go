// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"

	"go.tbhb.dev/afakt/internal/domain/agent"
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
func (s AgentStarter) Start(ctx context.Context, launch agent.Launch) error {
	_, err := s.Client.ExecuteWorkflow(ctx, startOptions(launch), "AgentLauncher", launch)
	if err != nil {
		return fmt.Errorf("start agent workflow: %w", err)
	}

	return nil
}

// startOptions are for one launch: its own ID and its worker's queue, run once, and cut
// off a minute after the hour that AgentLauncher gives a launch to wait and run.
func startOptions(launch agent.Launch) client.StartWorkflowOptions {
	const launchExecutionLimit = time.Hour + time.Minute

	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = agentWorkflowID(launch.LaunchID), "agents/"+launch.Worker
	opts.WorkflowExecutionTimeout = launchExecutionLimit
	opts.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	opts.WorkflowExecutionErrorWhenAlreadyStarted = true
	// The nil RetryPolicy disables workflow retries.

	return opts
}

func agentWorkflowID(launchID string) string { return "agent-launch/" + launchID }

// Result returns what the worker of a launch reported, and changes nothing. If the launch
// still runs at the end of ctx, the error is [agent.ErrLaunchPending].
func (s AgentStarter) Result(ctx context.Context, launchID string) (agent.Result, error) {
	var result agent.Result

	// Asking first tells a service that doesn't answer from a launch that runs.
	info, err := s.Client.DescribeWorkflowExecution(ctx, agentWorkflowID(launchID), "")
	if err != nil {
		return result, readError(ctx, err)
	}

	err = s.Client.GetWorkflow(ctx, agentWorkflowID(launchID), "").Get(ctx, &result)
	if err == nil {
		return result, nil
	}

	_, late := errors.AsType[*serviceerror.DeadlineExceeded](err)
	_, failed := errors.AsType[*temporal.WorkflowExecutionError](err)

	switch {
	case info.GetWorkflowExecutionInfo().GetStatus() == enums.WORKFLOW_EXECUTION_STATUS_RUNNING &&
		(late || errors.Is(err, context.DeadlineExceeded)):
		err = agent.ErrLaunchPending
	case failed:
		err = s.ending(ctx, launchID, err)
	case errors.Is(err, converter.ErrUnableToDecode):
		err = agent.ErrLaunchUnreadable
	default:
		err = readError(ctx, err)
	}

	return agent.Result{}, err
}

// unansweredError is the [agent.ErrLaunchUnavailable] of a read that Temporal
// didn't answer.
type unansweredError struct{ cause error }

func (e *unansweredError) Error() string { return "Temporal didn't answer: " + e.cause.Error() }

func (e *unansweredError) Unwrap() []error {
	return []error{agent.ErrLaunchUnavailable, e.cause}
}

// readError adds why the context ended, so that a caller who left counts as that.
func readError(ctx context.Context, err error) error {
	if _, missing := errors.AsType[*serviceerror.NotFound](err); missing {
		return agent.ErrLaunchNotFound
	}

	return &unansweredError{cause: errors.Join(err, ctx.Err())}
}

// ending says why a workflow ended without a result.
func (s AgentStarter) ending(ctx context.Context, launchID string, err error) error {
	expired, timedOut := errors.AsType[*temporal.TimeoutError](err)
	_, inActivity := errors.AsType[*temporal.ActivityError](err)

	switch {
	case !timedOut:
		return agent.ErrLaunchFailed
	case expired.TimeoutType() == enums.TIMEOUT_TYPE_HEARTBEAT:
		return agent.ErrLaunchSilent
	case expired.TimeoutType() == enums.TIMEOUT_TYPE_SCHEDULE_TO_START,
		!inActivity && !s.scheduled(ctx, launchID):
		return agent.ErrLaunchNotTaken
	default:
		return agent.ErrLaunchOverran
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
