// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run runs a command as the main process of a new local workload.
package run

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var errCommand = errors.New("give a command, and put -- before it")

// Runner runs a command in a new workload.
type Runner func(context.Context, factory.LocalWorkloads, []string, bool, io.Reader, io.Writer, io.Writer) error

// NewCmdRun constructs the run command.
func NewCmdRun(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "run -- COMMAND [ARG...]", "Run a command in a new workload"
	cmd.Long = "Create a local workload with the command as its main process, and wait for it. " +
		"The exit status is the command's own, or 125 when afakt fails. " +
		"A first interrupt goes to the command, and a second one stops waiting for it."
	cmd.Example = "  afakt workload run --local --rm -- make test\n" +
		"  echo hello | afakt workload run --local --rm -i -- cat"
	factory.RequireLocal(cmd)

	interactive := cmd.Flags().BoolP(
		"interactive", "i", false, "Pass standard input to the command",
	)
	remove := cmd.Flags().Bool("rm", false, "Delete the workload afterwards")

	// A usage error is afakt's own failure too, or it would read as the command's.
	requireLocal := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		if len(args) == 0 || command.ArgsLenAtDash() != 0 {
			return tool(cmdutil.FlagErrorFunc(command, errCommand))
		}

		return tool(requireLocal(command, args))
	}
	cmd.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		return tool(cmdutil.FlagErrorFunc(command, err))
	})

	cmd.RunE = func(command *cobra.Command, args []string) error {
		var stdin io.Reader
		if *interactive {
			stdin = command.InOrStdin()
		}

		return run(command.Context(), deps.LocalWorkloads, args, *remove, stdin,
			command.OutOrStdout(), command.ErrOrStderr())
	}

	return cmd
}

func tool(err error) error {
	if err == nil {
		return nil
	}

	return &cmdutil.ToolError{Err: err}
}

// Run streams the command's output and returns its exit status.
func Run(
	ctx context.Context,
	local factory.LocalWorkloads,
	args []string,
	remove bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	code, err := local.Run(ctx, args, remove, stdin, stdout, stderr)

	switch {
	case errors.Is(err, context.Canceled):
		return errors.Join(err)
	case err != nil:
		return tool(err)
	case code != 0:
		return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: code}}
	}

	return nil
}
