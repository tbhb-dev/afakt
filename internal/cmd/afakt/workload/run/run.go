// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run runs a command as the main process of a new local workload.
package run

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var (
	errCommand = errors.New("give a command, and put -- before it")
	errImage   = errors.New("--image needs a value")
)

// Runner runs a command in a new workload.
type Runner func(
	context.Context, factory.LocalWorkloads, workload.LocalRun, io.Reader, io.Writer, io.Writer,
) error

// NewCmdRun constructs the run command.
func NewCmdRun(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "run [--image REF] [--llm-profile NAME] [--rm] [-i] -- COMMAND [ARG...]"
	cmd.Short = "Run a command in a new workload"
	cmd.Long = "Run COMMAND as the main process of a new local workload and wait for it. Exit status 125 is afakt's own."
	cmd.Example = "  afakt workload run --local --rm -- make test\n" +
		"  afakt workload run --local --rm --image debian:stable -- apt --version\n" +
		"  echo hi | afakt workload run --local -i --rm -- cat"
	factory.RequireLocal(cmd)
	profile := factory.AddLLMProfile(cmd)

	var opts workload.LocalRun

	cmd.Flags().StringVar(&opts.Options.Image, "image", "", "Container image reference")
	cmd.Flags().BoolVar(&opts.Remove, "rm", false, "Delete the workload afterwards")
	cmd.Flags().BoolVarP(
		&opts.Streams.Input, "interactive", "i", false, "Pass standard input to the command",
	)

	// A usage error is afakt's own failure too, or it would read as the command's.
	requireLocal := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		return tool(checkFlags(requireLocal, command, args, opts))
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

		opts.Command = args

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
) error {
	err := require(command, args)
	switch {
	case err == nil && command.Flags().Changed("image") &&
		strings.TrimSpace(opts.Options.Image) == "":
		err = cmdutil.FlagErrorFunc(command, errImage)
	case len(args) == 0 || command.ArgsLenAtDash() != 0:
		err = cmdutil.FlagErrorFunc(command, errCommand)
	}

	return errors.Join(err)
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
