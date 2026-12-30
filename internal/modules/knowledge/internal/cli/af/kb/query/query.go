// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package query defines the af kb query command.
package query

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	cmdutil "go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
)

var errRoot = errors.New("--root requires a directory")

// Run finds the files that match every filter. A filter that can't be used is a
// *kbquery.UsageError.
type Run func(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error)

// NewCmdQuery constructs the query command.
func NewCmdQuery(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), run Run,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "query [NAME:VALUE...]", "Find pages and records by their fields"
	cmd.Long = "List the pages and records that match every filter, or all of them without a filter.\n" +
		"id:VALUE takes the permanent ID of a file, or the ID of a rule, and then shows the rule too.\n" +
		"field.KEY:VALUE compares any front matter field, with a dot before each nested name.\n" +
		"Exit 0 with or without results, 1 for a wrong filter or a failed read, and 2 for interruption."
	cmd.Example = "  af kb query type:Policy\n  af kb query id:go-layout-003"
	all := cmd.Flags().Bool("all", false, "Show every result")
	tree := cmd.Flags().String("root", "", "Search an unpacked source tree without Git")
	cmd.RunE = func(command *cobra.Command, filters []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		if command.Flags().Changed("root") && *tree == "" {
			return cmdutil.FlagErrorFunc(command, errRoot)
		}

		answer, err := run(command.Context(), cmdutil.StartDir(deps.Getenv), *tree, filters)
		if usage, ok := errors.AsType[*kbquery.UsageError](err); ok {
			return cmdutil.FlagErrorFunc(command, usage)
		}

		if err != nil {
			return fmt.Errorf("query pages: %w", err)
		}

		err = newReport(answer).write(deps.Stdout, output.Format, *all)
		if err != nil {
			return fmt.Errorf("write results: %w", err)
		}

		return nil
	}

	return cmd
}
