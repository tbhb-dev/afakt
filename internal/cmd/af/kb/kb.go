// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb groups the knowledge base commands.
package kb

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/check"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// NewCmdKB builds the knowledge base command group.
func NewCmdKB(deps factory.Factory, mode func() (cmdutil.OutputMode, error),
	load check.Load, changed check.Changed, rules *kblint.Set,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "kb", "Check the knowledge base"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(check.NewCmdCheck(deps, mode, load, changed, rules))

	return cmd
}
