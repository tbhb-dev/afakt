// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AgentQueuePrefix precedes a worker's name in its Temporal task queue.
const AgentQueuePrefix = "agents/"

// WorkerQueue returns the task queue for the named worker.
func WorkerQueue(name string) string { return AgentQueuePrefix + name }

// AgentLimits bounds one [AgentLauncher] activity execution.
type AgentLimits struct{ StartToClose, ScheduleToClose, Heartbeat time.Duration }

// DefaultAgentLimits returns the production timeouts for [AgentLauncher].
func DefaultAgentLimits() AgentLimits {
	const startToClose, scheduleToClose, heartbeat = 6 * time.Minute, 7 * time.Minute, time.Minute

	return AgentLimits{StartToClose: startToClose, ScheduleToClose: scheduleToClose, Heartbeat: heartbeat}
}

// AgentLauncher schedules one [workload.AgentLaunch] on the workflow's own queue.
func AgentLauncher(ctx workflow.Context, launch workload.AgentLaunch) (workload.AgentResult, error) {
	return RunAgent(ctx, launch, DefaultAgentLimits())
}

// RunAgent runs launch once on the workflow's queue with limits and no retries.
func RunAgent(ctx workflow.Context, launch workload.AgentLaunch, limits AgentLimits) (workload.AgentResult, error) {
	var opts workflow.ActivityOptions

	opts.TaskQueue = workflow.GetInfo(ctx).TaskQueueName
	opts.StartToCloseTimeout, opts.ScheduleToCloseTimeout = limits.StartToClose, limits.ScheduleToClose
	opts.HeartbeatTimeout, opts.WaitForCancellation = limits.Heartbeat, true
	opts.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: 1} //nolint:exhaustruct_v5 // One attempt needs no backoff.

	var result workload.AgentResult

	err := workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, opts), "RunHarness", launch).Get(ctx, &result)

	return result, err //nolint:wrapcheck // Preserve Temporal failure type.
}
