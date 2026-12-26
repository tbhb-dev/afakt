// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb groups the knowledge base commands.
package kb

import (
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/assemble"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/check"
	generateid "go.tbhb.dev/afakt/internal/cmd/af/kb/generate-id"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/query"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// NewCmdKB builds the knowledge base command group.
func NewCmdKB(deps factory.Factory, mode func() (cmdutil.OutputMode, error),
	load check.Load, changed check.Changed, rules *kblint.Set, find query.Run, collect assemble.Run,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "kb", "Check and query the knowledge base"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(
		assemble.NewCmdAssemble(deps, mode, collect),
		check.NewCmdCheck(deps, mode, load, changed, rules),
		query.NewCmdQuery(deps, mode, find),
		generateid.NewCmdGenerateID(deps, mode, time.Now),
	)

	return cmd
}
