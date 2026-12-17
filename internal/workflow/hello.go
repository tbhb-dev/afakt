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
