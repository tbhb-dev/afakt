// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/program"
)

var errArguments = errors.New("afakt-workload-proxy-next takes no argument but --version. " +
	"The supervisor of a workload starts it")

// run reads the supervisor's handover, builds the proxy, and runs it until the workload's end.
func run(ctx context.Context, process cli.Process) int {
	var plain cli.OutputMode

	// First, so that afaktup keeps this version for as long as the program runs.
	err := program.Hold(process.Version)
	if err != nil { //coverage:ignore Only an installed program fails here, in a child process.
		return cli.Exit(err, process.Stderr, plain)
	}

	root := NewCmdRoot(ctx, process, start)

	return cli.Exit(root.ExecuteContext(ctx), process.Stderr, plain)
}

// NewCmdRoot builds the proxy command without reading the handover.
func NewCmdRoot(
	ctx context.Context,
	process cli.Process,
	serve func(context.Context, cli.Process) error,
) *cobra.Command {
	root := new(cobra.Command)
	root.Use = "afakt-workload-proxy-next"
	root.SilenceErrors, root.SilenceUsage = true, true
	root.CompletionOptions.DisableDefaultCmd = true
	// Reject unexpected arguments without quoting them into the supervisor's log.
	root.DisableFlagParsing = true
	root.SetArgs(append([]string{}, process.Args...))
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) == 0 || versionOnly(args) {
			return nil
		}

		refused := new(cli.FlagError)
		refused.Err = errArguments

		return refused
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if versionOnly(args) {
			_, err := io.WriteString(cmd.OutOrStdout(), process.Version+"\n")
			if err != nil {
				return fmt.Errorf("write the version: %w", err)
			}

			return nil
		}

		return serve(ctx, process)
	}

	return root
}

func versionOnly(args []string) bool { return len(args) == 1 && args[0] == "--version" }

func start(ctx context.Context, process cli.Process) error {
	proxy, err := build(process, slog.New(slog.NewTextHandler(process.Stderr, nil)))
	if err != nil {
		return err
	}

	err = proxy.Run(ctx)
	if err != nil {
		return fmt.Errorf("run the workload proxy: %w", err)
	}

	return nil
}
