// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb groups the knowledge base commands.
package kb

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/assemble"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/check"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/export"
	generateid "go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/generate-id"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/query"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies the dependencies of the knowledge base commands.
type Options struct {
	Assemble   assemble.Options
	Check      check.Options
	Query      query.Options
	Export     export.Options
	GenerateID generateid.Options
}

// NewCmdKB builds the knowledge base command group.
func NewCmdKB(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "kb", "Check and query the knowledge base"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(
		assemble.NewCmdAssemble(opts.Assemble),
		check.NewCmdCheck(opts.Check),
		query.NewCmdQuery(opts.Query),
		export.NewCmdExport(opts.Export),
		generateid.NewCmdGenerateID(opts.GenerateID),
	)

	return cmd
}
