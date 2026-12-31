// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload"
)

// RegisterCLI adds the module's commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(workload.NewCmdWorkload(workload.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
		Subscribe: subscribe,
	}), worker.NewCmdWorker(worker.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
		ServerFlags: m.deps.ServerFlags,
	}))
}
