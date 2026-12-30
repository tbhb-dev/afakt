// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root groups the afakt-release root commands.
package root

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root/create"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root/renew"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies the dependencies of the root commands.
type Options struct {
	Create create.Options
	Renew  renew.Options
}

// NewCmdRoot constructs the root command group.
func NewCmdRoot(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "root", "Create and renew the release list root metadata"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(
		create.NewCmdCreate(opts.Create),
		renew.NewCmdRenew(opts.Renew),
	)

	return cmd
}
