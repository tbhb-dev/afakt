// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/program"
)

func prepareRun(process cli.Process) func(context.Context) int {
	if process.Version == "" {
		process.Version = "dev"
	}

	var mode cli.OutputMode

	err := program.Hold(process.Version)
	if err != nil {
		return func(context.Context) int { return cli.Exit(err, process.Stderr, mode) }
	}

	root := new(cobra.Command)
	// Keep the afaktup command path in help and diagnostics during the move.
	root.Use = "afaktup"
	root.Short = "Install and update afakt"
	root.Args = cli.WrapArgs(cobra.NoArgs)
	root.SilenceErrors, root.SilenceUsage = true, true
	showVersion := root.Flags().Bool("version", false, "Print the afaktup version")
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		if *showVersion {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), process.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		}

		return cmd.Help()
	}
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	root.SetHelpCommand(help)

	output, expired, err := registerModules(root, process)
	if err != nil {
		return func(context.Context) int { return cli.Exit(err, process.Stderr, mode) }
	}

	root.AddCommand(cli.NewCmdVersion(root.Name(), process, nil))
	root.SetArgs(process.Args)

	return func(ctx context.Context) int {
		ran, err := root.ExecuteContextC(ctx)
		if _, usage := errors.AsType[*cli.FlagError](err); usage {
			mode = output.UsageMode(ran, err, process.Args, process.Getenv)
		}

		// Only the limit ends a part this way. After an interruption, it says canceled.
		if err != nil && expired() {
			err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
		}

		return cli.Exit(err, process.Stderr, mode)
	}
}
