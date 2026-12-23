// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the release-root command tree.
package root

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/release-root/create"
	"go.tbhb.dev/afakt/internal/cmd/release-root/factory"
	"go.tbhb.dev/afakt/internal/cmd/release-root/renew"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdRoot builds release-root, with one runner behind each command.
func NewCmdRoot(
	deps factory.Factory, runCreate func(create.Options) error, runRenew func(renew.Options) error,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "release-root"
	cmd.Short = "Make and renew the root file of the signed release list"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)
	cmd.AddCommand(create.NewCmdCreate(deps, runCreate), renew.NewCmdRenew(deps, runRenew))

	return cmd
}
