// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AgentStarter submits an agent launch to the configured Temporal namespace.
type AgentStarter struct{ Client client.Client }

// Start waits for acknowledgement of one workflow ID, even if the SDK retries the RPC.
func (s AgentStarter) Start(ctx context.Context, launch workload.AgentLaunch) error {
	// A minute over the hour that AgentLauncher gives a launch to wait and run.
	const launchExecutionLimit = time.Hour + time.Minute

	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "agent-launch/"+launch.LaunchID, "agents/"+launch.Worker
	opts.WorkflowExecutionTimeout = launchExecutionLimit
	opts.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	opts.WorkflowExecutionErrorWhenAlreadyStarted = true

	// A nil RetryPolicy disables workflow retries.
	_, err := s.Client.ExecuteWorkflow(ctx, opts, "AgentLauncher", launch)
	if err != nil {
		return fmt.Errorf("start agent workflow: %w", err)
	}

	return nil
}
