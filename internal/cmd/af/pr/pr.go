// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pr groups the pull request commands.
package pr

import (
	"context"
	"fmt"
	"io"
	"os/exec"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/check"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/coverage"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/size"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/lintpackages"
	"go.tbhb.dev/afakt/internal/prsize"
)

// NewCmdPR builds the pull request command group.
func NewCmdPR(deps factory.Factory, mode func() (cmdutil.OutputMode, error)) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "pr", "Check pull requests"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	lint := func(ctx context.Context, base string) string {
		return lintpackages.Select(ctx, ".", base, deps.Stderr)
	}

	cmd.AddCommand(newSize(deps, mode), coverage.NewCmdCoverage(deps, mode),
		check.NewCmdCheck(deps, mode, part(newSize), part(coverage.NewCmdCoverage),
			lint, run, deps.RunTests))

	return cmd
}

func newSize(deps factory.Factory, mode func() (cmdutil.OutputMode, error)) *cobra.Command {
	return size.NewCmdSize(deps, mode, prsize.Measure)
}

// part runs another command of this group and captures its plain report.
func part(build func(factory.Factory, func() (cmdutil.OutputMode, error)) *cobra.Command,
) check.Part {
	return func(ctx context.Context, out io.Writer, args ...string) error {
		//nolint:exhaustruct_v5 // The commands write to Stdout alone.
		cmd := build(factory.Factory{Stdout: out}, func() (cmdutil.OutputMode, error) {
			return cmdutil.OutputMode{Format: cmdutil.ModePlain, Agent: false}, nil
		})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)

		return cmd.ExecuteContext(ctx)
	}
}

// run runs a program in the current folder.
func run(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error {
	//nolint:gosec // Each argument reaches the program as it is, without a shell.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}
