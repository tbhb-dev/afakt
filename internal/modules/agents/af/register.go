// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/shellguard"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent"
)

// RegisterCLI adds the module's commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(agent.NewCmdAgent(agent.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
		Invocation: m.deps.Invocation, SecretInvocation: m.deps.SecretInvocation,
		Refused: shellguard.Refused, LogRefusal: shellguard.Log,
	}))
}
