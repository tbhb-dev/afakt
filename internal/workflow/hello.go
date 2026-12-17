// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"
)

// HelloWorkflow returns the greeting produced by the server worker.
func HelloWorkflow(ctx workflow.Context, name string) (string, error) {
	const timeout = 5 * time.Second

	ctx = workflow.WithStartToCloseTimeout(ctx, timeout)

	var greeting string

	err := workflow.ExecuteActivity(ctx, "Hello", name).Get(ctx, &greeting)
	if err != nil {
		return "", fmt.Errorf("hello activity: %w", err)
	}

	return greeting, nil
}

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
