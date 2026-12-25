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
	context.Context, factory.LocalWorkloads, workload.LocalOptions, []string, bool, io.Writer, io.Writer,
) error

// NewCmdRun constructs the run command.
func NewCmdRun(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "run [--image REF] [--llm-profile NAME] -- COMMAND [ARG...]", "Run a command in a new workload"
	cmd.Long = "Run COMMAND as the main process of a new local workload and wait for it. Exit status 125 is afakt's own."
	cmd.Example = "  afakt workload run --local --rm -- make test\n" +
		"  afakt workload run --local --rm --image debian:stable -- apt --version"
	factory.RequireLocal(cmd)
	profile := factory.AddLLMProfile(cmd)

	var opts workload.LocalOptions

	cmd.Flags().StringVar(&opts.Image, "image", "", "Container image reference")
	remove := cmd.Flags().Bool("rm", false, "Delete the workload afterwards")

	// A usage error is afakt's own failure too, or it would read as the command's.
	requireLocal := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		err := requireLocal(command, args)
		switch {
		case err == nil && command.Flags().Changed("image") && strings.TrimSpace(opts.Image) == "":
			err = cmdutil.FlagErrorFunc(command, errImage)
		case len(args) == 0 || command.ArgsLenAtDash() != 0:
			err = cmdutil.FlagErrorFunc(command, errCommand)
		}

		return tool(err)
	}
	cmd.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		return tool(cmdutil.FlagErrorFunc(command, err))
	})

	cmd.RunE = func(command *cobra.Command, args []string) error {
		var err error

		opts.LLMProfile, err = factory.ReadyLLMProfile(command.Context(), deps.Server, *profile)
		if err != nil {
			return failure(err)
		}

		return run(command.Context(), deps.LocalWorkloads, opts, args, *remove,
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
	opts workload.LocalOptions,
	args []string,
	remove bool,
	stdout, stderr io.Writer,
) error {
	code, err := local.Run(ctx, opts, args, remove, stdout, stderr)

	if err == nil && code != 0 {
		return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: code}}
	}

	return failure(err)
}

// failure keeps an interruption apart from a failure of afakt.
func failure(err error) error {
	if errors.Is(err, context.Canceled) {
		return errors.Join(err)
	}

	return tool(err)
}
