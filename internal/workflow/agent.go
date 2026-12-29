// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

// WorkerQueue returns the task queue for the named worker.
func WorkerQueue(name string) string { return "agents/" + name }

// AgentLauncher schedules one [agent.Launch] on the workflow's own queue.
func AgentLauncher(
	ctx workflow.Context, launch agent.Launch,
) (agent.Result, error) {
	// scheduleToClose counts the wait for a busy worker, which runs one launch at a time.
	const startToClose, scheduleToClose, heartbeat = 6 * time.Minute, time.Hour, time.Minute

	var opts workflow.ActivityOptions

	opts.StartToCloseTimeout, opts.ScheduleToCloseTimeout, opts.HeartbeatTimeout = startToClose, scheduleToClose, heartbeat

	return RunAgent(ctx, launch, opts)
}

// RunAgent runs launch once on the workflow's queue with the supplied timeouts.
func RunAgent(
	ctx workflow.Context, launch agent.Launch, opts workflow.ActivityOptions,
) (agent.Result, error) {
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
