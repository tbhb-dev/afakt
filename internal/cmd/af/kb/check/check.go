// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package check defines the af kb check command.
package check

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// Load checks the repository and returns its report and current and base views.
type Load func(ctx context.Context, dir, base string, staged bool, pages []string) (
	kblint.Report, *kb.Corpus, *kb.Corpus, error,
)

// NewCmdCheck constructs the check command.
func NewCmdCheck(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), load Load, rules *kblint.Set,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check [PAGE...]", "Find mistakes in knowledge base pages"
	cmd.Long = "Check every page and report findings touching the selected pages.\n" +
		"Exit 1 for error findings or a failed check, 0 for advice or no findings, and 2 for interruption."
	cmd.Example = "  af kb check --staged"
	base := cmd.Flags().String("base", "origin/main", "Compare with the merge base of this commit")
	all := cmd.Flags().Bool("all", false, "Show every finding")
	staged := cmd.Flags().Bool("staged", false, "Check staged pages")
	cmd.RunE = func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		got, now, before, err := load(command.Context(), ".", *base, *staged, args)
		if err != nil {
			return fmt.Errorf("check pages: %w", err)
		}

		result := summarize(got, now, before, rules)

		err = result.write(deps.Stdout, output.Format, *all)
		if err != nil {
			return fmt.Errorf("write findings: %w", err)
		}

		if result.Errors > 0 {
			return &cmdutil.FindingsError{}
		}

		return nil
	}

	return cmd
}
