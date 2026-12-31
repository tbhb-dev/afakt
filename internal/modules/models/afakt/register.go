// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/models/internal/cli/afakt/llm"
	"go.tbhb.dev/afakt/internal/modules/models/internal/cli/afakt/llm/profile/create"
)

// RegisterCLI adds the module's commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(llm.NewCmdLLM(create.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
	}))
}
