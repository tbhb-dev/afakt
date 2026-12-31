// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/program"
)

func run(ctx context.Context, process cli.Process, deps factory) int {
	// First, so that afaktup keeps this version for as long as the program runs.
	err := program.Hold(process.Version)
	if err != nil { //coverage:ignore Only an installed program fails here, in a child process.
		// As afakt-workload says it: the line can end up in a workload's log file, so
		// it starts with the time.
		_, _ = fmt.Fprintln(process.Stderr, time.Now().Format("2006/01/02 15:04:05"), err)

		return deps.status(err)
	}

	root := NewCmdRoot(ctx, process, deps)
	err = root.ExecuteContext(ctx)

	var mode cli.OutputMode

	status := cli.Exit(err, process.Stderr, mode)
	if err != nil && status == 1 && deps.status(err) > status {
		return deps.status(err)
	}

	return status
}

// NewCmdRoot builds the supervisor's command without opening the workload.
func NewCmdRoot(ctx context.Context, process cli.Process, deps factory) *cobra.Command {
	root := new(cobra.Command)
	root.Use = "afakt-workload-next"
	root.Short = "Supervise one claimed workload"
	root.Version = process.Version
	root.Args = cli.WrapArgs(cobra.NoArgs)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetVersionTemplate("{{.Version}}\n")
	root.SetArgs(process.Args)
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.RunE = func(*cobra.Command, []string) error { return deps.serve(process.Stderr) }

	for name, execute := range deps.drivers {
		root.AddCommand(newCmdDriver(ctx, name, execute))
	}

	return root
}

func newCmdDriver(
	ctx context.Context, name string, execute func(context.Context, []string) error,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Hidden, cmd.DisableFlagParsing = name, true, true
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		err := execute(ctx, args)
		if err != nil {
			return fmt.Errorf("%s: %w", cmd.Name(), err)
		}

		return nil
	}

	return cmd
}
