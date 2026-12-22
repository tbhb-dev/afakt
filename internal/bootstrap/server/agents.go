// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func registerAgents(conn client.Client, agents *activities.Agents) (func(), error) {
	var opts worker.Options

	const heartbeat = 10 * time.Second

	opts.MaxHeartbeatThrottleInterval = heartbeat
	registry := worker.New(conn, workflow.AgentQueue, opts)
	registry.RegisterWorkflow(workflow.AgentDispatcher)
	registry.RegisterWorkflow(workflow.AgentLauncher)
	registry.RegisterWorkflow(workflow.WorkloadRelease)
	registry.RegisterWorkflow(workflow.WorkloadCreate)

	// An unregistered create activity would leave every create waiting.
	store, ok := agents.Workloads.Store.(port.WorkloadStore)
	if !ok {
		return nil, fmt.Errorf("workload store: %w", workload.ErrUnsupported)
	}

	registry.RegisterActivity(&activities.ResourceWorkloads{
		Store: store, Provider: agents.Workloads.VMProvider,
	})

	registry.RegisterActivity(agents)
	registry.RegisterActivity(agents.Workloads)

	err := registry.Start()
	if err != nil {
		return nil, fmt.Errorf("start agent worker: %w", err)
	}

	return registry.Stop, nil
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

// Create starts the single durable create for the resource ID.
func (c AgentClient) Create(ctx context.Context, resource workload.Resource) error {
	workloadID, err := workload.ParseID(resource.Workload.ID)
	if err != nil {
		return fmt.Errorf("workload ID: %w", err)
	}

	resource.Workload.ID = workloadID

	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "workload/"+workloadID, workflow.AgentQueue
	opts.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	opts.WorkflowExecutionErrorWhenAlreadyStarted = true

	_, err = c.Temporal.ExecuteWorkflow(ctx, opts, workflow.WorkloadCreate, resource)
	if err != nil {
		return fmt.Errorf("create workload: %w", err)
	}

	return nil
}
