// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package size defines the af pr size command.
package size

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/prsize"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	codeLimit = 400
	rawLimit  = 1500
)

// Measure counts the lines that head adds, as [prsize.Measure] does.
type Measure func(ctx context.Context, dir, base, head string, patterns []string) (prsize.Size, int, error)

// Options holds the dependencies of the size command.
type Options struct {
	Stdout  io.Writer
	Getenv  func(string) string
	Mode    func() (cli.OutputMode, error)
	Measure Measure
}

// NewCmdSize constructs the size command.
func NewCmdSize(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "size BASE HEAD", "Check how many lines a pull request adds"
	cmd.Long = fmt.Sprintf(`Check how many lines a pull request adds.

Count the lines that HEAD adds since it left BASE, in the current Git
repository. Fail over %d lines of code, or %d lines with comments, blank
lines, and data files.

Prose, generated files, and vendored files don't count. Neither do paths with
-pr-size in the .gitattributes file at BASE.

The environment variable %s leaves out more paths. It has patterns as in
.gitattributes, separated by colons, such as internal/app/**:api/**. A line with
pr-size in .gitattributes wins over it.`, codeLimit, rawLimit, prsize.ExemptVariable)
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(2)) //nolint:mnd // BASE and HEAD.
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := opts.Mode()
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		got, exempt, err := opts.Measure(command.Context(), ".", args[0], args[1],
			strings.Split(opts.Getenv(prsize.ExemptVariable), ":"))
		if err != nil {
			return err
		}

		return report(opts.Stdout, got, exempt, output.Format)
	}

	return cmd
}

func report(out io.Writer, got prsize.Size, exempt int, format string) error {
	var err error

	note := ""

	switch {
	case exempt == 1:
		note = prsize.ExemptVariable + " leaves out 1 file\n"
	case exempt > 1:
		note = fmt.Sprintf("%s leaves out %d files\n", prsize.ExemptVariable, exempt)
	}

	if format == cli.ModeJSON {
		err = json.NewEncoder(out).Encode(map[string]any{
			"schema_version": "v1",
			"code_lines":     got.Code, "code_limit": codeLimit,
			"raw_lines": got.Raw, "raw_limit": rawLimit,
			"pr_size_exempt_files": exempt,
		})
	} else {
		_, err = fmt.Fprintf(
			out,
			"code %d of %d lines\nraw  %d of %d lines\n%s",
			got.Code,
			codeLimit,
			got.Raw,
			rawLimit,
			note,
		)
	}

	if err != nil {
		return fmt.Errorf("write size: %w", err)
	}

	if got.Code > codeLimit || got.Raw > rawLimit {
		return prsize.ErrOverLimit
	}

	return nil
}
