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

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Fewer lines that can run than smallest are too noisy to judge.
const percent, smallest = 80, 10

var errUncovered = errors.New("tests run too few of the changed lines, so test the listed ones")

// NewCmdCoverage constructs the coverage command.
func NewCmdCoverage(deps factory.Factory, mode func() (cmdutil.OutputMode, error)) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "coverage [BASE] PROFILE", "Check that tests run the changed Go lines"
	cmd.Long = fmt.Sprintf(`Check that tests run the changed Go lines.

Run it at the root of the checked-out change, with the go.cover files of bazel
test --config=cover joined into PROFILE. It fails under %d%% of %d or more changed
lines that can run. Without BASE, it lists each package instead, and passes.`, percent, smallest)
	cmd.Args = cmdutil.WrapArgs(cobra.RangeArgs(1, 2)) //nolint:mnd // BASE and PROFILE.
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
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
		case cmdutil.ModeJSON:
			err = json.NewEncoder(deps.Stdout).Encode(got)
		default:
			_, err = io.WriteString(deps.Stdout, got.text())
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
