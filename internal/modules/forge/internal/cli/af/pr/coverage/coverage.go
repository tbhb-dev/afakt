// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package coverage defines the af pr coverage command.
package coverage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Fewer lines that can run than smallest are too noisy to judge.
const percent, smallest = 80, 10

var errUncovered = errors.New("tests run too few of the changed lines: write a test for the " +
	"listed ones or, for code that only a child process can run, mark it " + marker + " REASON")

// Options holds the dependencies of the coverage command.
type Options struct {
	Stdout io.Writer
	Mode   func() (cli.OutputMode, error)
}

// NewCmdCoverage constructs the coverage command.
func NewCmdCoverage(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "coverage [BASE] PROFILE", "Check that tests run the changed Go lines"
	cmd.Long = fmt.Sprintf(`Check that tests run the changed Go lines.

Run it at the root of the checked-out change, with the go.cover files of bazel
test --config=cover joined into PROFILE. It fails under %d%% of %d or more changed
lines that can run. Without BASE, it lists each package instead, and passes.

A %s REASON comment on a function or a block leaves its lines out, except
under %s. Each marker that the change adds or changes is listed.`,
		percent, smallest, marker, domain)
	cmd.Args = cli.WrapArgs(cobra.RangeArgs(1, 2)) //nolint:mnd // BASE and PROFILE.
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := opts.Mode()
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		// Everything before PROFILE, which is BASE or nothing.
		all, base := len(args) == 1, strings.Join(args[:len(args)-1], "")

		got, err := measure(command.Context(), base, args[len(args)-1])
		if err != nil {
			return err
		}

		if all {
			got.Details = got.shares()
		}

		switch output.Format {
		case cli.ModeJSON:
			err = json.NewEncoder(opts.Stdout).Encode(got)
		default:
			_, err = io.WriteString(opts.Stdout, got.text())
		}

		if err != nil {
			return fmt.Errorf("write coverage: %w", err)
		}

		if !all && got.Runnable >= smallest && got.Covered*100 < percent*got.Runnable {
			return errUncovered
		}

		return nil
	}

	return cmd
}
