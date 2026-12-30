// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

func run(ctx context.Context, process cli.Process, deps factory) int {
	root := NewCmdRoot(process, deps)
	err := root.ExecuteContext(ctx)

	var mode cli.OutputMode
	status := cli.Exit(err, process.Stderr, mode)
	if err != nil && status == 1 && deps.status(err) > status {
		return deps.status(err)
	}

	return status
}

// NewCmdRoot builds the supervisor's command without opening the workload.
func NewCmdRoot(process cli.Process, deps factory) *cobra.Command {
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
		root.AddCommand(newCmdDriver(name, execute))
	}

	return root
}

func newCmdDriver(name string, execute func(context.Context, []string) error) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Hidden, cmd.DisableFlagParsing = name, true, true
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := execute(cmd.Context(), args); err != nil {
			return fmt.Errorf("%s: %w", cmd.Name(), err)
		}

		return nil
	}

	return cmd
}
