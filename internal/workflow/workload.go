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

// WorkloadCreate provisions an independent workload on the embedded worker. A
// failed or cancelled boot ends Lost. If the guest's destruction can't be
// confirmed, the row stays Releasing and this workflow retries until it is.
func WorkloadCreate(ctx workflow.Context, resource workload.Resource) error {
	const attempts = 3

	const attemptTimeout, bootTimeout = 3 * time.Minute, 10 * time.Minute

	const heartbeatTimeout = 30 * time.Second

	ctx = workflow.WithStartToCloseTimeout(ctx, attemptTimeout)
	ctx = workflow.WithHeartbeatTimeout(ctx, heartbeatTimeout)
	ctx = workflow.WithWaitForCancellation(ctx, true)

	var policy temporal.RetryPolicy

	policy.MaximumAttempts = attempts
	boot := workflow.WithScheduleToCloseTimeout(workflow.WithRetryPolicy(ctx, policy), bootTimeout)

	err := workflow.ExecuteActivity(boot, "CreateWorkload", resource).Get(boot, nil)
	if err == nil {
		return nil
	}

	// A cancel doesn't stop the cleanup, and no attempt limit abandons it.
	cleanup, _ := workflow.NewDisconnectedContext(ctx)
	policy.MaximumAttempts, policy.MaximumInterval = 0, time.Minute
	cleanup = workflow.WithRetryPolicy(cleanup, policy)

	return errors.Join(err, workflow.ExecuteActivity(cleanup, "DestroyWorkload", resource).Get(cleanup, nil))
}
