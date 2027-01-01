// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package check defines the af pr check command.
package check

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Part runs another pull request command with this environment, and writes its
// report to out.
type Part func(
	ctx context.Context, out io.Writer, getenv func(string) string, args ...string,
) error

// PartOf runs the command that build makes, and leaves its errors to the caller.
func PartOf(build func(out io.Writer, getenv func(string) string) *cobra.Command) Part {
	return func(
		ctx context.Context, out io.Writer, getenv func(string) string, args ...string,
	) error {
		cmd := build(out, getenv)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)

		return cmd.ExecuteContext(ctx)
	}
}

// Lint returns the packages that golangci-lint checks for the change from base.
type Lint func(ctx context.Context, base string) string

// Exec runs a program in the current folder.
type Exec func(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error

// Tests runs bazelisk test, whose output goes to out. If that fails, it also returns
// Bazel's events as text.
type Tests func(ctx context.Context, out io.Writer, args ...string) (string, error)

// Options holds the dependencies of the check command.
type Options struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Mode           func() (cli.OutputMode, error)
	Size, Coverage Part
	Lint           Lint
	Run            Exec
	RunTests       Tests
}

// NewCmdCheck constructs the check command.
func NewCmdCheck(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check", "Check a pull request before pushing"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	base := cmd.Flags().String("base", "",
		"Compare with the merge base of this commit (default $AFAKT_PR_BASE, else origin/main)")
	hook := cmd.Flags().Bool("hook", false, "Leave out golangci-lint, the prose tests, "+
		"the check of linter exceptions, and a push of anything but HEAD")
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		output, err := opts.Mode()
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		// bazelisk run starts a program in its runfiles folder.
		err = os.Chdir(cmp.Or(opts.Getenv("BUILD_WORKSPACE_DIRECTORY"), "."))
		if err != nil {
			return fmt.Errorf("open the workspace: %w", err)
		}

		//nolint:exhaustruct_v5 // check fills in the rest.
		checks := checker{
			size:     opts.Size,
			coverage: opts.Coverage,
			lint:     opts.Lint,
			run:      opts.Run,
			runTests: opts.RunTests,
			stderr:   opts.Stderr,
			hook:     *hook,
			getenv:   opts.Getenv,
		}
		checks.report = report{Schema: "v1", Passed: true} //nolint:exhaustruct_v5 // As above.

		err = checks.check(command.Context(),
			cmp.Or(*base, opts.Getenv("AFAKT_PR_BASE"), "origin/main"))
		if err != nil {
			return err
		}

		if output.Format == cli.ModeJSON {
			err = json.NewEncoder(opts.Stdout).Encode(checks.report)
		} else {
			_, err = io.WriteString(opts.Stdout, checks.report.text())
		}

		if err != nil {
			return fmt.Errorf("write checks: %w", err)
		}

		if !checks.report.Passed {
			return &cli.FindingsError{}
		}

		return nil
	}

	return cmd
}
