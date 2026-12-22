// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// WorkloadCreate provisions an independent workload on the embedded worker.
func WorkloadCreate(ctx workflow.Context, resource workload.Resource) error {
	const bootTimeout = 3 * time.Minute
	const heartbeatTimeout = 30 * time.Second

	var opts workflow.ActivityOptions

	opts.TaskQueue = AgentQueue
	opts.StartToCloseTimeout = bootTimeout
	opts.HeartbeatTimeout = heartbeatTimeout
	opts.WaitForCancellation = true
	opts.RetryPolicy = &temporal.RetryPolicy{}
	ctx = workflow.WithActivityOptions(ctx, opts)

	err := workflow.ExecuteActivity(ctx, "CreateWorkload", resource).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("create workload: %w", err)
	}

	return nil
}
