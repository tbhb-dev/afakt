// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"errors"
	"time"

	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// WorkloadCreate provisions an independent workload on the embedded worker.
func WorkloadCreate(ctx workflow.Context, resource workload.Resource) error {
	const (
		bootTimeout      = 3 * time.Minute
		heartbeatTimeout = 30 * time.Second
	)

	ctx = workflow.WithStartToCloseTimeout(ctx, bootTimeout)
	ctx = workflow.WithHeartbeatTimeout(ctx, heartbeatTimeout)
	ctx = workflow.WithWaitForCancellation(ctx, true)

	return errors.Join(workflow.ExecuteActivity(ctx, "CreateWorkload", resource).Get(ctx, nil))
}
