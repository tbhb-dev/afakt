// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflows

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/activities"
)

const (
	createTimeout = time.Minute
	// followTimeout is longer than a launch can take with its wait, work, and cleanup.
	followTimeout = 24 * time.Hour
	// heartbeatTimeout is how soon another attempt goes on after the server ended.
	heartbeatTimeout = 30 * time.Second
	retryPause       = time.Second
	maxRetryPause    = 30 * time.Second
)

// agentLaunch gives one launch its workload, and follows that until the launch has its
// result.
func agentLaunch(ctx workflow.Context, launchID string) error {
	var steps activities.Launches // Only the methods' names count here.

	err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, stepOptions(createTimeout, 0)),
		steps.CreateAgentWorkload, launchID,
	).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("create the launch's workload: %w", err)
	}

	err = workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, stepOptions(followTimeout, heartbeatTimeout)),
		steps.FollowAgentLaunch, launchID,
	).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("follow the launch: %w", err)
	}

	return nil
}

// stepOptions are for an activity that's tried until it succeeds.
func stepOptions(limit, heartbeat time.Duration) workflow.ActivityOptions {
	var retry temporal.RetryPolicy

	retry.InitialInterval, retry.MaximumInterval = retryPause, maxRetryPause

	var options workflow.ActivityOptions

	options.StartToCloseTimeout, options.HeartbeatTimeout = limit, heartbeat
	options.RetryPolicy = &retry

	return options
}
