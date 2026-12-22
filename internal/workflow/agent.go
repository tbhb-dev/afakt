// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/execution"
)

// AgentQueue serves the embedded worker.
const AgentQueue = "agents"

//nolint:ireturn // Temporal passes options through workflow.Context.
func options(ctx workflow.Context) workflow.Context {
	const attempts = 3

	ctx = workflow.WithStartToCloseTimeout(ctx, time.Minute)

	var policy temporal.RetryPolicy

	policy.MaximumAttempts = attempts

	return workflow.WithRetryPolicy(ctx, policy)
}

// provisioning gives the image fetch the time that a slow connection needs. The
// fetch itself fails on silence, and the heartbeat finds a lost worker and
// delivers cancellation.
//
//nolint:ireturn // Temporal passes options through workflow.Context.
func provisioning(ctx workflow.Context) workflow.Context {
	const limit, heartbeat = time.Hour, 30 * time.Second

	ctx = workflow.WithStartToCloseTimeout(ctx, limit)
	ctx = workflow.WithHeartbeatTimeout(ctx, heartbeat)

	return workflow.WithWaitForCancellation(ctx, true)
}

// AgentDispatcher admits a stored request and waits for the selected worker.
func AgentDispatcher(ctx workflow.Context, requestID string) (execution.AgentLaunch, error) {
	ctx = workflow.WithWaitForCancellation(options(ctx), true)

	var launch execution.AgentLaunch

	err := workflow.ExecuteActivity(ctx, "QueueLaunch", requestID).Get(ctx, &launch)
	if err != nil {
		return launch, fmt.Errorf("admit request: %w", err)
	}

	if launch.Outcome == execution.Refused {
		return launch, nil
	}

	err = place(ctx, launch)
	if err == nil {
		var opts workflow.ChildWorkflowOptions

		opts.WorkflowID, opts.TaskQueue, opts.WaitForCancellation = "agent-launch/"+launch.ID, AgentQueue, true
		child := workflow.WithChildOptions(ctx, opts)

		var result execution.AgentLaunch

		err = workflow.ExecuteChildWorkflow(child, AgentLauncher, launch.ID).Get(child, &result)
		if err == nil {
			return result, nil
		}
	}

	launch.Outcome, launch.Reason = execution.Failed, execution.WorkerLost
	if ctx.Err() != nil {
		launch.Outcome, launch.Reason = execution.Cancelled, execution.Killed
	}

	if errors.Is(err, errFull) {
		launch.Outcome, launch.Reason = execution.Refused, execution.NoCapacity
	}

	return finish(ctx, launch)
}

var errFull = errors.New("queue timeout")

func place(ctx workflow.Context, launch execution.AgentLaunch) error {
	deadline := workflow.Now(ctx).Add(launch.Spec.QueueTimeout)

	for {
		var ready bool

		err := workflow.ExecuteActivity(ctx, "PlaceLaunch", launch.ID).Get(ctx, &ready)
		if err != nil {
			return fmt.Errorf("place: %w", err)
		}

		if ready {
			return nil
		}

		remaining := deadline.Sub(workflow.Now(ctx))
		if remaining <= 0 {
			return errFull
		}

		err = workflow.Sleep(ctx, min(time.Second, remaining))
		if err != nil {
			return fmt.Errorf("queue: %w", err)
		}

		if !workflow.Now(ctx).Before(deadline) {
			return errFull
		}
	}
}

// AgentLauncher owns the slot through collection and cleanup.
func AgentLauncher(ctx workflow.Context, launchID string) (execution.AgentLaunch, error) {
	ctx = options(ctx)

	var launch execution.AgentLaunch

	launch.ID = launchID

	err := workflow.ExecuteActivity(provisioning(ctx), "ProvisionWorkload", launchID).
		Get(ctx, &launch)
	if err == nil {
		err = workflow.ExecuteActivity(workflow.WithWaitForCancellation(ctx, true), "PrepareWorkspace", launchID).
			Get(ctx, nil)
	}

	launch.Outcome, launch.Reason = execution.Failed, execution.WorkloadFailed
	if err == nil {
		run(ctx, &launch)
	}

	cleanup, _ := workflow.NewDisconnectedContext(ctx)
	if ctx.Err() != nil {
		launch.Outcome, launch.Reason = execution.Cancelled, execution.Killed
	}

	if launch.Outcome == execution.Cancelled || launch.Outcome == execution.TimedOut {
		err = workflow.ExecuteActivity(cleanup, "Kill", launchID).Get(cleanup, nil)
		if err != nil {
			workflow.GetLogger(ctx).Error("kill failed", "error", err)
		}
	}

	err = workflow.ExecuteActivity(cleanup, "Collect", launchID).Get(cleanup, nil)
	if err != nil && launch.Outcome == execution.Succeeded {
		launch.Outcome, launch.Reason = execution.Failed, execution.OutputInvalid
	}

	return finish(cleanup, launch)
}

func run(ctx workflow.Context, launch *execution.AgentLaunch) {
	const defaultTimeout = 24 * time.Hour

	timeout := launch.Spec.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	ctx = workflow.WithStartToCloseTimeout(ctx, timeout)
	ctx = workflow.WithHeartbeatTimeout(ctx, time.Minute)

	var policy temporal.RetryPolicy

	policy.MaximumAttempts = 1
	ctx = workflow.WithRetryPolicy(ctx, policy)

	var code int

	err := workflow.ExecuteActivity(ctx, "RunHarness", launch.ID).Get(ctx, &code)
	switch {
	case temporal.IsTimeoutError(err):
		launch.Outcome, launch.Reason = execution.TimedOut, execution.Timeout
	case err != nil || code != 0:
		launch.Outcome, launch.Reason = execution.Failed, execution.HarnessError
	default:
		launch.Outcome, launch.Reason = execution.Succeeded, ""
	}
}

func finish(ctx workflow.Context, launch execution.AgentLaunch) (execution.AgentLaunch, error) {
	ctx, _ = workflow.NewDisconnectedContext(ctx)

	err := workflow.ExecuteActivity(ctx, "Cleanup", launch.ID, launch.Outcome, launch.Reason).
		Get(ctx, &launch)
	if err != nil {
		return launch, fmt.Errorf("cleanup: %w", err)
	}

	return launch, nil
}

// WorkloadRelease is the only workflow that terminates a workload.
func WorkloadRelease(ctx workflow.Context, id string) error {
	ctx = options(ctx)

	err := workflow.ExecuteActivity(ctx, "ReleaseWorkload", id).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("release: %w", err)
	}

	return nil
}
