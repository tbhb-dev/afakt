// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package exec runs a command in a local workload.
package exec

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const minExecArgs = 2

// Runner executes a command in a workload.
type Runner func(
	context.Context, factory.LocalWorkloads, string, []string, io.Reader, io.Writer, io.Writer,
) error

// NewCmdExec constructs the exec command.
func NewCmdExec(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "exec ID -- COMMAND [ARG...]", "Run a command and return its exit status"
	cmd.Long = "Run a command in a local workload. Use -- to separate afakt flags from the guest command " +
		"and its arguments. The command returns the exit status of the guest command. " +
		"The guest command reads an empty input unless -i passes standard input to it. " +
		"An interrupt or terminate signal goes to the guest command, which is killed if it doesn't end soon, " +
		"and the exit status is 2. An interrupted command gets no end of its input."
	cmd.Example = "  afakt workload exec --local ID -- uname -a\n" +
		"  echo hello | afakt workload exec -i --local ID -- cat"
	cmd.Args = cmdutil.WrapArgs(cobra.MinimumNArgs(minExecArgs))
	factory.RequireLocal(cmd)

	interactive := cmd.Flags().BoolP(
		"interactive", "i", false, "Pass standard input to the command",
	)

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, args []string) error {
		var stdin io.Reader
		if *interactive {
			stdin = command.InOrStdin()
		}

		return run(
			command.Context(), local, args[0], args[1:], stdin,
			command.OutOrStdout(), command.ErrOrStderr(),
		)
	}

	return cmd
}

// Run streams guest output and returns its exit status.
func Run(
	ctx context.Context,
	local factory.LocalWorkloads,
	id string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	code, err := local.Exec(ctx, id, args, stdin, stdout, stderr)
	if err == nil && code != 0 {
		return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: code}}
	}

	return errors.Join(err)
}
