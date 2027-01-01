// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agent groups the agent commands.
package agent

import (
	"github.com/spf13/cobra"

	checkcommand "go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent/check-command"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent/result"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Options is what the agent command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	// SecretInvocation is the start of a command line that reaches the same server with
	// the program that has the secret commands.
	SecretInvocation func() string
	// Refused and LogRefusal are what check-command asks of the shell parser.
	Refused    func(list, text string) (string, error)
	LogRefusal func(line string)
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
		checkcommand.NewCmdCheckCommand(checkcommand.Options{
			Process: opts.Process, Refused: opts.Refused, LogRefusal: opts.LogRefusal,
		}, checkcommand.Run),
		run.NewCmdRun(run.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			Invocation: opts.Invocation,
		}, run.Run),
		result.NewCmdResult(result.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			Invocation: opts.Invocation, SecretInvocation: opts.SecretInvocation,
		}, result.Run),
	)

	return cmd
}
