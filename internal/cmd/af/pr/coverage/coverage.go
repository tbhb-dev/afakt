// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package coverage defines the af pr coverage command.
package coverage

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	percent  = 80
	smallest = 10 // Fewer lines that can run are too noisy to judge.
	listed   = 10
)

var errUncovered = errors.New("tests run too few of the changed lines, so test the listed ones")

// NewCmdCoverage constructs the coverage command.
func NewCmdCoverage(deps factory.Factory, mode func() (cmdutil.OutputMode, error)) *cobra.Command {
	cmd := new(cobra.Command)

	var all bool

	cmd.Use, cmd.Short = "coverage BASE PROFILES...", "Check that tests run the changed Go lines"
	cmd.Long = fmt.Sprintf(`Check that tests run the changed Go lines.

Run it at the root of the checked-out change. It reads each go.cover file under
the PROFILES directories, such as the one that bazel info bazel-testlogs prints
after bazel test --config=cover. It fails when tests ran under %d%% of the lines
that changed since BASE and can run. Fewer than %d such lines pass.

Tests, test data, generated files, and vendored files don't count. It lists what
else it leaves out: package main, files that this system doesn't build, and paths
with -pr-coverage in the .gitattributes file at BASE, such as packages that run
only in a VM.

With --all, give PROFILES alone. It prints the total and the %d weakest
packages, and doesn't fail for low coverage.`, percent, smallest, listed)
	cmd.Flags().BoolVar(&all, "all", false, "measure every Go file")
	cmd.Args = cmdutil.WrapArgs(cobra.MinimumNArgs(1))
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		base := ""
		if !all {
			if len(args) < 2 { //nolint:mnd // BASE and PROFILES.
				return cmdutil.FlagErrorFunc(command, errors.New("give BASE and PROFILES"))
			}

			base, args = args[0], args[1:]
		}

		got, err := measure(command.Context(), base, args)
		if err != nil {
			return err
		}

		if all {
			got.Weakest, got.Uncovered, got.Skipped = got.weakest(listed), nil, nil
		}

		if output.Format == cmdutil.ModeJSON {
			err = json.NewEncoder(deps.Stdout).Encode(got)
		} else {
			_, err = deps.Stdout.Write(got.text())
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
