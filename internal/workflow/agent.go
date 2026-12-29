// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"errors"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

// WorkerQueue returns the task queue for the named worker.
func WorkerQueue(name string) string { return "agents/" + name }

// AgentLauncher schedules one [agent.Launch] on the workflow's own queue. It checks the
// launch again, because somebody can start the workflow without the server's check.
func AgentLauncher(
	ctx workflow.Context, launch agent.Launch,
) (agent.Result, error) {
	err := launch.Validate()
	if err != nil && errors.Is(err, agent.ErrInvalidLaunch) {
		result := unscheduled(launch, agent.Failed, agent.InvalidLaunch)
		result.Stderr = err.Error()

		return result, nil
	}

	limits := launch.Limits(workflow.Now(ctx).Sub(workflow.GetInfo(ctx).WorkflowStartTime))

	var opts workflow.ActivityOptions

	// The wait for a busy worker, which runs one launch at a time, takes nothing from the run.
	opts.StartToCloseTimeout, opts.ScheduleToStartTimeout = limits.Activity, limits.Wait
	opts.HeartbeatTimeout = time.Minute

	return RunAgent(ctx, launch, opts)
}

// RunAgent runs launch once on the workflow's queue with the supplied timeouts. Without
// time for a worker to take it, it schedules nothing.
func RunAgent(
	ctx workflow.Context, launch agent.Launch, opts workflow.ActivityOptions,
) (agent.Result, error) {
	// Temporal reads a timeout of zero as no limit.
	if opts.ScheduleToStartTimeout <= 0 {
		return unscheduled(launch, agent.TimedOut, agent.NotTaken), nil
	}

	opts.TaskQueue = workflow.GetInfo(ctx).TaskQueueName
	opts.WaitForCancellation = true

	var retry temporal.RetryPolicy

	retry.MaximumAttempts = 1
	opts.RetryPolicy = &retry

	var result agent.Result

	err := workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, opts), "RunHarness", launch).
		Get(ctx, &result)

	return result, err //nolint:wrapcheck // Preserve Temporal failure type.
}

// unscheduled is the result of a launch that no worker got.
func unscheduled(launch agent.Launch, outcome agent.Outcome, reason string) agent.Result {
	var result agent.Result

	result.LaunchID, result.Outcome, result.Reason = launch.LaunchID, outcome, reason

	return result
}
