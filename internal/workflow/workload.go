// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"errors"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AgentQueue is the task queue of workload creates.
const AgentQueue = "agents"

// WorkloadCreate provisions an independent workload on a worker of AgentQueue. A
// failed or cancelled boot ends Lost. If the guest's destruction can't be
// confirmed, the row stays Terminating and this workflow retries until it is. A
// create whose row the store refuses fails without one.
func WorkloadCreate(ctx workflow.Context, resource workload.Resource) error {
	const attempts, heartbeat, attempt = 3, 30 * time.Second, 3 * time.Minute

	// A boot fetches its images, and a slow download that still moves must go on.
	// The fetch gives each part of an image 6 hours and its own tries, and fails on
	// silence. A shorter limit here would end a download that has time left, so this
	// one is an hour longer, for the rest of the boot. All attempts share it. The
	// heartbeat finds a lost worker, and its next attempt gets what's left.
	const bootLimit = 7 * time.Hour

	ctx = workflow.WithStartToCloseTimeout(ctx, attempt)
	ctx = workflow.WithWaitForCancellation(ctx, true)

	var policy temporal.RetryPolicy

	policy.MaximumAttempts = attempts
	boot := workflow.WithStartToCloseTimeout(workflow.WithRetryPolicy(ctx, policy), bootLimit)
	boot = workflow.WithScheduleToCloseTimeout(boot, bootLimit)
	boot = workflow.WithHeartbeatTimeout(boot, heartbeat)

	err := workflow.ExecuteActivity(boot, "CreateWorkload", resource).Get(boot, nil)
	if err == nil {
		return nil
	}

	// A cancel doesn't stop the cleanup, and no attempt limit abandons it.
	cleanup, _ := workflow.NewDisconnectedContext(ctx)
	policy.MaximumAttempts, policy.MaximumInterval = 0, time.Minute
	cleanup = workflow.WithRetryPolicy(cleanup, policy)

	destroyed := workflow.ExecuteActivity(cleanup, "DestroyWorkload", resource).Get(cleanup, nil)

	return errors.Join(err, destroyed)
}
