// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the afaktup command tree.
package root

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/check"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/install"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/service"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/update"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/version"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdRoot builds the afaktup command tree.
func NewCmdRoot(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afaktup", "Install and update afakt"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	showVersion := cmd.Flags().Bool("version", false, "Print the afaktup version")
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		if *showVersion {
			return version.Run(c.OutOrStdout(), deps.Version)
		}

		return c.Help()
	}
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)
	cmd.AddCommand(check.NewCmdCheck(deps, deps.Check))
	cmd.AddCommand(install.NewCmdInstall(deps, deps.Install))
	cmd.AddCommand(service.NewCmdService(deps))
	cmd.AddCommand(update.NewCmdUpdate(deps, deps.Update))
	cmd.AddCommand(version.NewCmdVersion(deps, version.Run))

	return cmd
}
