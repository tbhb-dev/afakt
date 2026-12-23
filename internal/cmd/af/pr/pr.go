// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pr groups the pull request commands.
package pr

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/coverage"
	"go.tbhb.dev/afakt/internal/cmd/af/pr/size"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/prcoverage"
	"go.tbhb.dev/afakt/internal/prsize"
)

// NewCmdPR builds the pull request command group.
func NewCmdPR(deps factory.Factory, mode func() (cmdutil.OutputMode, error)) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "pr", "Check pull requests"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(
		size.NewCmdSize(deps, mode, prsize.Measure),
		coverage.NewCmdCoverage(deps, mode, prcoverage.Measure),
	)

	return cmd
}
