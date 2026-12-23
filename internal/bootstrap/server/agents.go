// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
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

func registerAgents(
	conn client.Client, store port.WorkloadStore, provider port.VMProvider,
) (func(), error) {
	var opts worker.Options

	const heartbeat = 10 * time.Second

	opts.MaxHeartbeatThrottleInterval = heartbeat
	registry := worker.New(conn, workflow.AgentQueue, opts)
	registry.RegisterWorkflow(workflow.WorkloadCreate)
	registry.RegisterActivity(&activities.ResourceWorkloads{Store: store, Provider: provider})

	err := registry.Start()
	if err != nil {
		return nil, fmt.Errorf("start agent worker: %w", err)
	}

	return registry.Stop, nil
}

// AgentClient starts and cancels workflows for the API without holding guest handles.
type AgentClient struct{ Temporal client.Client }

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

	return errors.Join(err)
}
