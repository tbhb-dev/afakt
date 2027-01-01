// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker"
)

// RegisterCLI adds the module's commands to the root command.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(worker.NewCmdWorker(worker.Options{
		Client: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
		Worker: m.deps.Worker, FolderVariable: m.deps.WorkerFolderVariable,
		Terminal:    m.deps.Terminal,
		ServerFlags: m.deps.ServerFlags,
	}))
}
