// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package temporal starts the workflows of agent launches in the server's Temporal.
package temporal

import (
	"context"
	"errors"
	"fmt"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

var (
	_ app.Workflows = Launches{Client: nil, Queue: ""}
	_ error         = (*serviceerror.WorkflowExecutionAlreadyStarted)(nil)
)

// Launches starts the workflows of launches on Queue.
type Launches struct {
	Client client.Client
	Queue  string
}

// Start starts the workflow of a new launch, and refuses a second one of its ID. One
// that's there already is that of this launch, which a sweep started first.
func (l Launches) Start(ctx context.Context, launchID string) error {
	options := l.options(launchID)
	options.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	options.WorkflowExecutionErrorWhenAlreadyStarted = true

	err := l.start(ctx, options, launchID)

	if _, started := errors.AsType[*serviceerror.WorkflowExecutionAlreadyStarted](err); started {
		return nil
	}

	return err
}

// Ensure starts the workflow of a launch that has none running, also after one that
// ended without the launch's result. A running one stays as it is.
func (l Launches) Ensure(ctx context.Context, launchID string) error {
	return l.start(ctx, l.options(launchID), launchID)
}

// options are for a workflow without a time limit: the launch has its own limits.
func (l Launches) options(launchID string) client.StartWorkflowOptions {
	var options client.StartWorkflowOptions

	options.ID, options.TaskQueue = domain.WorkflowID(launchID), l.Queue

	return options
}

func (l Launches) start(
	ctx context.Context, options client.StartWorkflowOptions, launchID string,
) error {
	_, err := l.Client.ExecuteWorkflow(ctx, options, domain.LaunchWorkflow, launchID)
	if err != nil {
		return fmt.Errorf("start agent workflow: %w", err)
	}

	return nil
}
