// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker groups the worker commands.
package worker

import (
	"os"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/cordon"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/join"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/label"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/leave"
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
	// Worker returns the client of the worker whose folder is folder, on this computer.
	Worker func(folder string) (*sdk.Client, error)
	// FolderVariable names the worker's folder when --data-dir doesn't.
	FolderVariable string
	// Terminal opens the terminal that the person is at, to ask a question there.
	Terminal func() (keyboard, screen *os.File, err error)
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
		join.NewCmdJoin(join.Options{
			Connect: func(dataDir string) (join.Worker, error) { return opts.dialLocal(dataDir) },
			Ask:     opts.ask, Stdin: opts.Process.Stdin, Hostname: os.Hostname,
			FolderVariable: opts.FolderVariable, Process: opts.Process, Output: opts.Output,
		}, join.Run),
		leave.NewCmdLeave(leave.Options{
			Connect: func(dataDir string) (leave.Worker, error) { return opts.dialLocal(dataDir) },
			Ask:     opts.ask, FolderVariable: opts.FolderVariable,
			Process: opts.Process, Output: opts.Output,
		}, leave.Run),
		token.NewCmdToken(token.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			ServerFlags: opts.ServerFlags,
		}),
	)

	return cmd
}
