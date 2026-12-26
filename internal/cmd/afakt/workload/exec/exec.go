// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package exec runs a command in a local workload.
package exec

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const minExecArgs = 2

// Options describes one exec invocation.
type Options struct {
	ID       string
	Terminal string //exhaustruct:optional // Empty runs without a PTY.
	Args     []string
}

// Runner executes a command in a workload.
type Runner func(
	context.Context, factory.LocalWorkloads, Options, io.Reader, io.Writer, io.Writer,
) error

// NewCmdExec constructs the exec command.
func NewCmdExec(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "exec [-i [-t]] ID -- COMMAND [ARG...]", "Run a command and return its exit status"
	cmd.Long = "Run a command in a local workload. Use -- to separate afakt flags from the guest command " +
		"and its arguments. The command returns the exit status of the guest command. " +
		"The guest command reads an empty input unless -i passes standard input to it. " +
		"Add -t to give the command a terminal; press Ctrl-P and then Ctrl-Q to leave one that doesn't answer. " +
		"An interrupt or terminate signal goes to the guest command, which is killed if it doesn't end soon, " +
		"and the exit status is 2. An interrupted command gets no end of its input."
	cmd.Example = "  afakt workload exec --local ID -- uname -a\n" +
		"  echo hello | afakt workload exec -i --local ID -- cat\n" +
		"  afakt workload exec -it --local ID -- vi README.md"
	cmd.Args = cmdutil.WrapArgs(cobra.MinimumNArgs(minExecArgs))
	factory.RequireLocal(cmd)

	interactive := cmd.Flags().BoolP(
		"interactive", "i", false, "Pass standard input to the command",
	)
	tty := cmd.Flags().BoolP("tty", "t", false, "Give the command a terminal")

	requireLocal := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		err := requireLocal(command, args)
		if err == nil && *tty {
			err = factory.CheckTerminal(command, *interactive)
		}

		return errors.Join(err)
	}

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, args []string) error {
		var (
			stdin    io.Reader
			terminal string
		)

		if *interactive {
			stdin = command.InOrStdin()
		}

		if *tty {
			terminalType, _ := deps.LookupEnv("TERM")
			terminal = cmp.Or(terminalType, "dumb")
		}

		return run(
			command.Context(), local, Options{ID: args[0], Terminal: terminal, Args: args[1:]},
			stdin, command.OutOrStdout(), command.ErrOrStderr(),
		)
	}

	return cmd
}

// Run streams guest output and returns its exit status.
func Run(
	ctx context.Context,
	local factory.LocalWorkloads,
	opts Options,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	var (
		code int
		err  error
	)

	if opts.Terminal != "" {
		terminal, _ := stdin.(*os.File)
		code, err = local.Terminal(ctx, opts.ID, opts.Terminal, opts.Args, terminal, stdout, stderr)
	} else {
		code, err = local.Exec(ctx, opts.ID, opts.Args, stdin, stdout, stderr)
	}

	if code != 0 {
		return errors.Join(cmdutil.ChildExit(code, err))
	}

	return errors.Join(err)
}
