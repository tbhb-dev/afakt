// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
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

// WorkloadRelease is the only workflow that terminates a workload.
func WorkloadRelease(ctx workflow.Context, id string) error {
	ctx = options(ctx)

	err := workflow.ExecuteActivity(ctx, "ReleaseWorkload", id).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("release: %w", err)
	}

	return nil
}
