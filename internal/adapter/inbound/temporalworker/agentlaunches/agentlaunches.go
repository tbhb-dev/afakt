// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentlaunches says what a named worker takes for launches of agents: the
// workflow AgentLauncher and its activities, on the worker's queue. Part 5 of the split of
// workloads from agents removes it.
package agentlaunches

import (
	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Work returns the registration of one worker's launches, which harness runs.
func Work(harness *activities.AgentHarness) temporalworker.Work {
	return temporalworker.Work{
		Queue: workflow.WorkerQueue(harness.Worker),
		Register: func(registry temporalworker.Registry) {
			registry.RegisterWorkflow(workflow.AgentLauncher)
			registry.RegisterActivity(harness)
		},
	}
}
