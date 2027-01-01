// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/cli/afakt/secret"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/cli/afakt/secret/create"
)

// RegisterCLI adds the module's commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(secret.NewCmdSecret(create.Options{
		Client: m.deps.Client, Invocation: m.deps.Invocation,
		WorkloadInvocation: m.deps.WorkloadInvocation, Process: m.deps.Process,
		Output: m.deps.Output, Prompter: m.deps.Prompter,
	}))
}
