// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/af/workload"
)

// RegisterCLI adds the module's workload commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(workload.NewCmdWorkload(workload.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
	}))
}
