// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workflows has the workflows of agents.
package workflows

import (
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

// Register adds the module's workflows to registry.
func Register(registry worker.Registry) {
	var options workflow.RegisterOptions

	options.Name = domain.LaunchWorkflow

	registry.RegisterWorkflowWithOptions(agentLaunch, options)
}
