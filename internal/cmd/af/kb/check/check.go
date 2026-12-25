// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package check defines the af kb check command.
package check

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

var errRoot = errors.New(
	"--root requires a directory and cannot be combined with --base or --staged",
)

// Load checks the repository and returns its report and current and base views.
// With changed, only those pages are checked against the schemas.
type Load func(
	ctx context.Context, dir, tree, base string, staged bool, pages []string,
	changed func(page string) bool,
) (kblint.Report, *kb.Corpus, *kb.Corpus, error)

// NewCmdCheck constructs the check command.
func NewCmdCheck(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), load Load, changed Changed,
	rules *kblint.Set,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check [PAGE...]", "Find mistakes in knowledge base pages"
	cmd.Long = "Check every page and report findings touching the selected pages.\n" +
		"Exit 1 for error findings or a failed check, 0 for advice or no findings, and 2 for interruption.\n" +
		"With --format hook, answer the post-edit hook of an agent's harness instead."
	cmd.Example = "  af kb check --staged"
	base := cmd.Flags().String("base", "origin/main", "Compare with the merge base of this commit")
	all := cmd.Flags().Bool("all", false, "Show every finding")
	tree := cmd.Flags().String("root", "", "Check an unpacked source tree without Git")
	staged := cmd.Flags().Bool("staged", false, "Check staged pages")
	run := func(command *cobra.Command, args []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		commit := *base

		if command.Flags().Changed("root") {
			if *tree == "" || command.Flags().Changed("base") || command.Flags().Changed("staged") {
				return cmdutil.FlagErrorFunc(command, errRoot)
			}

			commit = ""
		}

		dir := cmdutil.StartDir(deps.Getenv)

		got, now, before, err := load(command.Context(), dir, *tree, commit, *staged, args, nil)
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
	cmd.RunE = withHook(deps, load, changed, rules, run)

	return cmd
}
