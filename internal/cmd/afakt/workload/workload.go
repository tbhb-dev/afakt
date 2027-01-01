// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload groups the workload commands.
package workload

import (
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/create"
	remove "go.tbhb.dev/afakt/internal/cmd/afakt/workload/delete"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/exec"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/list"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/shell"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdWorkload builds the workload command group.
func NewCmdWorkload(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "workload", "Manage workloads"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return c.Help()
	}
	cmd.AddCommand(
		create.NewCmdCreate(deps, create.Run),
		run.NewCmdRun(deps, run.Run),
		exec.NewCmdExec(deps, exec.Run),
		shell.NewCmdShell(deps, shell.Run),
		list.NewCmdList(deps, time.Now, list.Run),
		view.NewCmdView(deps, view.Run),
		remove.NewCmdDelete(deps, remove.Run),
	)

	return cmd
}
