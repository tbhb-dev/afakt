// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/afakt/agent"
)

// RegisterCLI adds the module's commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(agent.NewCmdAgent(agent.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
		Invocation: m.deps.Invocation, WorkloadInvocation: m.deps.WorkloadInvocation,
	}))
}
