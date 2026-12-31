// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload groups the workload commands.
package workload

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/create"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/list"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/logs"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/stop"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Options is what the workload command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// NewCmdWorkload builds the workload command group.
func NewCmdWorkload(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "workload", "Manage workloads"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return c.Help()
	}
	cmd.AddCommand(
		create.NewCmdCreate(create.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, create.Run),
		list.NewCmdList(list.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, list.Run),
		view.NewCmdView(view.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, view.Run),
		logs.NewCmdLogs(logs.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, logs.Run),
		stop.NewCmdStop(stop.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, stop.Run),
	)

	return cmd
}
