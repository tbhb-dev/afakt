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

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AgentStarter submits an agent launch to the configured Temporal namespace.
type AgentStarter struct{ Client client.Client }

var (
	_ error = (*serviceerror.DeadlineExceeded)(nil)
	_ error = (*serviceerror.NotFound)(nil)
	_ error = (*temporal.WorkflowExecutionError)(nil)
	_ error = (*temporal.TimeoutError)(nil)
)

// Start waits for acknowledgement of one workflow ID, even if the SDK retries the RPC.
func (s AgentStarter) Start(ctx context.Context, launch workload.AgentLaunch) error {
	const launchExecutionLimit = 8 * time.Minute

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

func agentWorkflowID(id string) string { return "agent-launch/" + id }

// Result reads one launch without changing its execution. It checks the workflow
// status first so a service that never answers cannot look like a running launch.
func (s AgentStarter) Result(ctx context.Context, launchID string) (workload.AgentResult, error) {
	workflowID := agentWorkflowID(launchID)
	get := func(ctx context.Context, result *workload.AgentResult) error {
		return errors.Join(s.Client.GetWorkflow(ctx, workflowID, "").Get(ctx, result))
	}
	running := func(ctx context.Context) (bool, error) {
		info, err := s.Client.DescribeWorkflowExecution(ctx, workflowID, "")

		status := info.GetWorkflowExecutionInfo().GetStatus()

		return status == enums.WORKFLOW_EXECUTION_STATUS_RUNNING, errors.Join(err)
	}

	return readResult(ctx, launchID, get, running)
}

func readResult(
	ctx context.Context, launchID string, get func(context.Context, *workload.AgentResult) error,
	running func(context.Context) (bool, error),
) (workload.AgentResult, error) {
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()

	var result workload.AgentResult

	live, err := running(ctx)
	if err != nil {
		return agentResult(launchID, result, err)
	}

	err = get(ctx, &result)
	_, rpcDeadline := errors.AsType[*serviceerror.DeadlineExceeded](err)

	if live && errors.Is(ctx.Err(), context.DeadlineExceeded) && (rpcDeadline || errors.Is(err, context.DeadlineExceeded)) {
		return workload.AgentResult{}, workload.ErrLaunchPending
	}

	return agentResult(launchID, result, err)
}

func agentResult(key string, got workload.AgentResult, err error) (workload.AgentResult, error) {
	if err == nil && got.LaunchID == key && validResult(got) {
		return got, nil
	}

	var ended workload.AgentResult

	ended.LaunchID, ended.Outcome = key, agentrun.Lost
	ended.Reason = "result-missing-workload-may-still-run"

	_, executionFailed := errors.AsType[*temporal.WorkflowExecutionError](err)
	_, missing := errors.AsType[*serviceerror.NotFound](err)

	switch {
	case err == nil, errors.Is(err, converter.ErrUnableToDecode):
	case executionFailed:
		ended.Outcome, ended.Reason = executionOutcome(err)
	case missing:
		return workload.AgentResult{}, workload.ErrLaunchNotFound
	default:
		return workload.AgentResult{}, workload.ErrLaunchUnavailable
	}

	return ended, nil
}

func validResult(result workload.AgentResult) bool {
	if result.Outcome == agentrun.Succeeded {
		return result.ExitCode != nil && *result.ExitCode == 0 && result.Reason == ""
	}

	return result.Outcome == agentrun.Failed || result.Outcome == agentrun.Lost ||
		result.Outcome == agentrun.TimedOut
}

func executionOutcome(err error) (agentrun.Outcome, string) {
	expired, ok := errors.AsType[*temporal.TimeoutError](err)
	if ok {
		switch expired.TimeoutType() {
		case enums.TIMEOUT_TYPE_HEARTBEAT:
			return agentrun.Lost, "heartbeat-timeout-workload-may-still-run"
		case enums.TIMEOUT_TYPE_SCHEDULE_TO_START:
			return agentrun.TimedOut, "activity-not-started"
		case enums.TIMEOUT_TYPE_START_TO_CLOSE, enums.TIMEOUT_TYPE_SCHEDULE_TO_CLOSE:
			return agentrun.TimedOut, "execution-timeout-workload-may-still-run"
		case enums.TIMEOUT_TYPE_UNSPECIFIED:
		}
	}

	return agentrun.Lost, "execution-failed-workload-may-still-run"
}
