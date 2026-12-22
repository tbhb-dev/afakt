// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func registerAgents(conn client.Client, agents *activities.Agents) (func(), error) {
	var opts worker.Options

	const heartbeat = 10 * time.Second

	opts.MaxHeartbeatThrottleInterval = heartbeat
	registry := worker.New(conn, workflow.AgentQueue, opts)
	registry.RegisterWorkflow(workflow.WorkloadRelease)
	registry.RegisterActivity(agents.Workloads)

	err := registry.Start()
	if err != nil {
		return nil, fmt.Errorf("start agent worker: %w", err)
	}

	return registry.Stop, nil
}

// AgentClient starts workflows for the API without holding guest handles.
type AgentClient struct{ Temporal client.Client }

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
