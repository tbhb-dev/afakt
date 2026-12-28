// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pr groups the pull request commands.
package pr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
			lint, run, runTests))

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

// runTests runs bazelisk test, and returns its events if it fails. It asks for them as
// text: a caller may want them as JSON, and Bazel writes only the last file that it's
// asked for in one form.
func runTests(ctx context.Context, out io.Writer, args ...string) (string, error) {
	events, err := os.CreateTemp("", "bazel-events-*")
	if err != nil {
		return "", fmt.Errorf("create the events file: %w", err)
	}

	defer func() { _ = errors.Join(events.Close(), os.Remove(events.Name())) }()

	err = run(ctx, out, out, "bazelisk",
		append([]string{"test", "--build_event_text_file=" + events.Name()}, args...)...)
	if err == nil {
		return "", nil
	}

	content, readErr := os.ReadFile(events.Name())

	return string(content), errors.Join(err, readErr)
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
