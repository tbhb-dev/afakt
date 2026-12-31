// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker groups the worker commands.
package worker

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/token"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Options is what the worker command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// NewCmdWorker builds the worker command group.
func NewCmdWorker(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "worker", "Manage workers"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(token.NewCmdToken(token.Options{
		Client: opts.Client, Process: opts.Process, Output: opts.Output,
	}))

	return cmd
}
