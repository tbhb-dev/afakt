// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shell opens an interactive terminal in a local workload.
package shell

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var errTerminal = errors.New(
	"shell requires a terminal on stdin; use workload exec for non-interactive commands",
)

// Runner opens a terminal in a workload.
type Runner func(context.Context, factory.LocalWorkloads, string, string, *os.File, io.Writer, io.Writer) error

// NewCmdShell constructs the shell command.
func NewCmdShell(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "shell ID", "Open an interactive shell"
	cmd.Long = "Open an interactive shell in a local workload. " +
		"The command exits with the shell's exit status. " +
		"Press Ctrl-P and then Ctrl-Q to leave a shell that doesn't answer. " +
		"That also ends the shell in the workload, if that's possible."
	cmd.Example = "  afakt workload shell --local ID"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(1))
	factory.RequireLocal(cmd)

	cmd.RunE = func(command *cobra.Command, args []string) error {
		stdin, ok := command.InOrStdin().(*os.File)
		if !ok || !term.IsTerminal(int(stdin.Fd())) {
			return errTerminal
		}

		terminalType, _ := deps.LookupEnv("TERM")

		return run(command.Context(), deps.LocalWorkloads, args[0], terminalType,
			stdin, command.OutOrStdout(), command.ErrOrStderr())
	}

	return cmd
}

// Run opens the shell and returns its exit status.
func Run(ctx context.Context, local factory.LocalWorkloads, id, terminalType string,
	stdin *os.File, stdout, stderr io.Writer,
) error {
	code, err := local.Shell(ctx, id, terminalType, stdin, stdout, stderr)
	if err == nil && code != 0 {
		return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: code}}
	}

	return errors.Join(err)
}
