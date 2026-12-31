// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agent groups the agent commands.
package agent

import (
	"context"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/afakt/agent/exec"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/afakt/agent/result"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/agents"
)

// Options is what the agent command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
}

// NewCmdAgent builds the agent command group.
func NewCmdAgent(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "agent", "Run agents and read their results"
	// Cobra checks the arguments only of a command that runs, so that a mistyped command
	// fails.
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return c.Help()
	}
	cmd.AddCommand(
		exec.NewCmdExec(exec.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			Invocation: opts.Invocation, Ops: execOps(),
		}, exec.Run),
		result.NewCmdResult(result.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			Invocation: opts.Invocation,
		}, result.Run),
	)

	return cmd
}

// execOps gives exec --wait the reading and showing of agent result, so that both
// commands show a launch the same way.
func execOps() exec.Operations {
	return exec.Operations{
		Read: func(
			ctx context.Context, server exec.Server, launchID string,
		) (agents.AgentLaunchResult, bool, error) {
			return result.Read(ctx, server, launchID)
		},
		Show: func(streams exec.Streams, launch agents.AgentLaunchResult) error {
			return result.Show(result.View{
				Format: streams.Format, Out: streams.Out, ErrOut: streams.ErrOut,
				Invocation: streams.Invocation, Screen: nil,
			}, launch)
		},
	}
}
