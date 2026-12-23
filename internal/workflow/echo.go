// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"
)

// EchoWorkflow dispatches Echo to the separate compute worker.
func EchoWorkflow(ctx workflow.Context, message string) (string, error) {
	const timeout = 5 * time.Second

	ctx = workflow.WithTaskQueue(ctx, "compute")
	ctx = workflow.WithStartToCloseTimeout(ctx, timeout)

	var result string

	err := workflow.ExecuteActivity(ctx, "Echo", message).Get(ctx, &result)
	if err != nil {
		return "", fmt.Errorf("echo activity: %w", err)
	}

	return result, nil
}
