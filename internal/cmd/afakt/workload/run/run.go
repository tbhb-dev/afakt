// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run runs a command as the main process of a new local workload.
package run

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var (
	errCommand = errors.New(
		"give a command after --, or name an image with --image to run its own command",
	)
	errImage   = errors.New("--image needs a value")
	errNoInput = errors.New("-t needs -i too: give -it")
	errNoTTY   = errors.New("-t needs a terminal on standard input: in a script, leave -t out")
)

// Runner runs a command in a new workload.
type Runner func(
	context.Context, factory.LocalWorkloads, workload.LocalRun, io.Reader, io.Writer, io.Writer,
) error

// commandWithHelp returns a command that has the usage and help text of run.
func commandWithHelp() *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "run [--disk NAME=SIZE] [--image REF] [--llm-profile NAME] [--allow-private ADDRESS:PORT]... " +
		"[--rm] [-i [-t]] [-- COMMAND [ARG...]]"
	cmd.Short = "Run a command in a new workload"
	cmd.Long = "Run COMMAND as the main process of a new local workload and wait for it. " +
		"With --image and without COMMAND, run the image's own command. Exit status 125 is afakt's own."
	cmd.Example = "  afakt workload run --local --rm -- make test\n" +
		"  afakt workload run --local --rm --image alpine/curl --allow-private 10.0.0.5:80 -- http://10.0.0.5\n" +
		"  afakt workload run --local --rm --image debian:stable -- apt --version\n" +
		"  afakt workload run --local --rm --image hello-world\n" +
		"  echo hi | afakt workload run --local -i --rm -- cat\n" +
		"  afakt workload run --local -it --rm -- sh"

	return cmd
}

// NewCmdRun constructs the run command.
func NewCmdRun(deps factory.Factory, run Runner) *cobra.Command {
	cmd := commandWithHelp()
	factory.RequireLocal(cmd)
	profile := factory.AddLLMProfile(cmd)
	disks := factory.AddDisks(cmd)

	var (
		opts workload.LocalRun
		tty  bool
	)

	cmd.Flags().StringVar(&opts.Options.Image, "image", "", "Container image reference")
	factory.AddAllowPrivate(cmd, &opts.Options.AllowPrivate)
	cmd.Flags().BoolVar(&opts.Remove, "rm", false, "Delete the workload afterwards")
	cmd.Flags().BoolVarP(
		&opts.Streams.Input, "interactive", "i", false, "Pass standard input to the command",
	)
	cmd.Flags().BoolVarP(&tty, "tty", "t", false, "Give the command a terminal")

	// A usage error is afakt's own failure too, or it would read as the command's.
	requireLocal := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		return tool(checkFlags(requireLocal, command, args, opts, tty))
	}
	cmd.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		return tool(cmdutil.FlagErrorFunc(command, err))
	})
	cmd.RunE = func(command *cobra.Command, args []string) error {
		var err error

		opts.Options.LLMProfile, err = factory.ReadyLLMProfile(
			command.Context(), deps.Server, *profile,
		)
		if err != nil {
			return tool(err)
		}

		opts.Options.Disks, opts.Command = *disks, args

		if tty {
			terminalType, _ := deps.LookupEnv("TERM")
			opts.Streams.Terminal = cmp.Or(terminalType, "dumb")
		}

		var stdin io.Reader
		if opts.Streams.Input {
			stdin = command.InOrStdin()
		}

		return run(command.Context(), deps.LocalWorkloads, opts, stdin,
			command.OutOrStdout(), command.ErrOrStderr())
	}

	return cmd
}

func checkFlags(
	require func(*cobra.Command, []string) error,
	command *cobra.Command,
	args []string,
	opts workload.LocalRun,
	tty bool,
) error {
	err := require(command, args)
	switch {
	case err == nil && command.Flags().Changed("image") &&
		strings.TrimSpace(opts.Options.Image) == "":
		err = cmdutil.FlagErrorFunc(command, errImage)
	case err == nil && badCommand(command, args):
		err = cmdutil.FlagErrorFunc(command, errCommand)
	}

	if err == nil && tty {
		err = checkTerminal(command, opts.Streams.Input)
	}

	return errors.Join(err)
}

// badCommand reports words before --, or a missing command. Only an image can
// bring a command of its own.
func badCommand(command *cobra.Command, args []string) bool {
	if len(args) == 0 {
		return !command.Flags().Changed("image")
	}

	return command.ArgsLenAtDash() != 0
}

// checkTerminal refuses -t without the input and the terminal that it needs.
func checkTerminal(command *cobra.Command, input bool) error {
	if !input {
		return errors.Join(cmdutil.FlagErrorFunc(command, errNoInput))
	}

	stdin, ok := command.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(stdin.Fd())) {
		return errors.Join(cmdutil.FlagErrorFunc(command, errNoTTY))
	}

	return nil
}

// tool marks err as afakt's own failure, unless it's an interruption.
func tool(err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return errors.Join(err)
	}

	return &cmdutil.ToolError{Err: err}
}

// Run streams the command's output and returns its exit status.
func Run(
	ctx context.Context,
	local factory.LocalWorkloads,
	opts workload.LocalRun,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	code, err := local.Run(ctx, opts, stdin, stdout, stderr)

	if code != 0 {
		return errors.Join(cmdutil.ChildExit(code, err))
	}

	return tool(err)
}
