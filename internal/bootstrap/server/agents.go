// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func registerAgents(srv *temporalserver.Server, agents *activities.Agents) {
	var opts worker.Options

	const heartbeat = 10 * time.Second

	opts.MaxHeartbeatThrottleInterval = heartbeat
	srv.NewWorkerWithOptions(workflow.AgentQueue, func(registry worker.Registry) {
		registry.RegisterWorkflow(workflow.AgentDispatcher)
		registry.RegisterWorkflow(workflow.AgentLauncher)
		registry.RegisterWorkflow(workflow.WorkloadRelease)
		registry.RegisterActivity(agents)
	}, opts)
}

// AgentClient starts and cancels workflows for the API without holding guest handles.
type AgentClient struct{ Temporal client.Client }

// Dispatch starts admission for a persisted request.
func (c AgentClient) Dispatch(ctx context.Context, requestID string) error {
	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "agent-launch-request/"+requestID, workflow.AgentQueue

	_, err := c.Temporal.ExecuteWorkflow(ctx, opts, workflow.AgentDispatcher, requestID)
	if err != nil {
		return fmt.Errorf("dispatch: %w", err)
	}

	return nil
}

// Kill requests cancellation of a placed launch.
func (c AgentClient) Kill(ctx context.Context, launchID string) error {
	err := c.Temporal.CancelWorkflow(ctx, "agent-launch/"+launchID, "")
	if err != nil {
		return fmt.Errorf("cancel: %w", err)
	}

	return nil
}

// Release requests explicit workload termination.
func (c AgentClient) Release(ctx context.Context, workloadID string) error {
	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "workload/"+workloadID+"/release", workflow.AgentQueue

	_, err := c.Temporal.ExecuteWorkflow(ctx, opts, workflow.WorkloadRelease, workloadID)
	if err != nil {
		return fmt.Errorf("release: %w", err)
	}

	return nil
}
