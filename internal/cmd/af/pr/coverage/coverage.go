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
)

var errUncovered = errors.New("tests run too few of the changed lines, so test the listed ones")

// NewCmdCoverage constructs the coverage command.
func NewCmdCoverage(deps factory.Factory, mode func() (cmdutil.OutputMode, error)) *cobra.Command {
	cmd := new(cobra.Command)

	var all bool

	cmd.Use, cmd.Short = "coverage BASE PROFILE", "Check that tests run the changed Go lines"
	cmd.Long = fmt.Sprintf(`Check that tests run the changed Go lines.

Run it at the root of the checked-out change, with the go.cover files of bazel
test --config=cover joined into PROFILE. It fails when tests ran under %d%% of the
lines changed since BASE that can run. Fewer than %d such lines pass. It lists the
lines that no test ran and the files that don't count.

With --all, give PROFILE alone. It prints the total and each package, and doesn't
fail for low coverage.`, percent, smallest)
	cmd.Flags().BoolVar(&all, "all", false, "measure every Go file")
	cmd.Args = cmdutil.WrapArgs(cobra.RangeArgs(1, 2)) //nolint:mnd // BASE and PROFILE.
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		base := ""
		if !all {
			if len(args) < 2 { //nolint:mnd // As above.
				return cmdutil.FlagErrorFunc(command, errors.New("give BASE and PROFILE"))
			}

			base = args[0]
		}

		got, err := measure(command.Context(), base, args[len(args)-1])
		if err != nil {
			return err
		}

		if all {
			got.Details = got.shares()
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
