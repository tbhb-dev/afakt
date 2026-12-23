// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package size defines the af pr size command.
package size

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/prsize"
)

const (
	codeLimit = 400
	rawLimit  = 1500
)

var errOverLimit = errors.New(
	"the change is over the size limit, so split it into stacked pull requests",
)

// NewCmdSize constructs the size command.
func NewCmdSize(
	deps factory.Factory,
	mode func() (cmdutil.OutputMode, error),
	measure func(ctx context.Context, dir, base, head string) (prsize.Size, error),
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "size BASE HEAD", "Check how many lines a pull request adds"
	cmd.Long = fmt.Sprintf(`Check how many lines a pull request adds.

Count the lines that HEAD adds since it left BASE, in the current Git
repository. Fail over %d lines of code, or %d lines with comments, blank
lines, and data files.

Prose, generated files, and vendored files don't count. Neither do paths with
-pr-size in the .gitattributes file at BASE.`, codeLimit, rawLimit)
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(2)) //nolint:mnd // BASE and HEAD.
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		got, err := measure(command.Context(), ".", args[0], args[1])
		if err != nil {
			return err
		}

		return report(deps.Stdout, got, output.Format)
	}

	return cmd
}

func report(out io.Writer, got prsize.Size, format string) error {
	var err error

	if format == cmdutil.ModeJSON {
		err = json.NewEncoder(out).Encode(map[string]any{
			"schema_version": "v1",
			"code_lines":     got.Code, "code_limit": codeLimit,
			"raw_lines": got.Raw, "raw_limit": rawLimit,
		})
	} else {
		_, err = fmt.Fprintf(
			out,
			"code %d of %d lines\nraw  %d of %d lines\n",
			got.Code,
			codeLimit,
			got.Raw,
			rawLimit,
		)
	}

	if err != nil {
		return fmt.Errorf("write size: %w", err)
	}

	if got.Code > codeLimit || got.Raw > rawLimit {
		return errOverLimit
	}

	return nil
}
