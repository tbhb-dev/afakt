// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker groups the worker commands.
package worker

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/cordon"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/label"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/list"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/remove"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/token"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/uncordon"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Options is what the worker command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// ServerFlags returns the flags that a person gave to name the server, as a shell
	// reads them and with a space before them, or nothing.
	ServerFlags func() string
}

// NewCmdWorker builds the worker command group.
func NewCmdWorker(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "worker", "Manage workers"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return c.Help()
	}
	cmd.AddCommand(
		list.NewCmdList(list.Options{
			Connect: func() (list.Server, error) { return connect(opts.Client) },
			Process: opts.Process, Output: opts.Output,
		}, list.Run),
		remove.NewCmdRemove(remove.Options{
			Connect: func() (remove.Server, error) { return connect(opts.Client) },
		}, remove.Run),
		label.NewCmdLabel(label.Options{
			Connect: func() (label.Server, error) { return connect(opts.Client) },
		}, label.Run),
		cordon.NewCmdCordon(cordon.Options{
			Connect: func() (cordon.Server, error) { return connect(opts.Client) },
		}, cordon.Run),
		uncordon.NewCmdUncordon(uncordon.Options{
			Connect: func() (uncordon.Server, error) { return connect(opts.Client) },
		}, uncordon.Run),
		token.NewCmdToken(token.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			ServerFlags: opts.ServerFlags,
		}),
	)

	return cmd
}
