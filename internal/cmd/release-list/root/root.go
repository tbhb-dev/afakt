// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the release-list command tree.
package root

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/release-list/factory"
	"go.tbhb.dev/afakt/internal/cmd/release-list/publish"
	"go.tbhb.dev/afakt/internal/cmd/release-list/renew"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdRoot builds release-list, with one runner behind each command.
func NewCmdRoot(
	deps factory.Factory, runPublish func(publish.Options) error,
	runRenew func(renew.Options) error,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "release-list"
	cmd.Short = "Maintain the signed list of releases"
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
	cmd.AddCommand(publish.NewCmdPublish(deps, runPublish), renew.NewCmdRenew(deps, runRenew))

	return cmd
}
