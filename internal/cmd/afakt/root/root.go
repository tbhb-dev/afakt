// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the afakt command tree.
package root

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
)

// NewCmdRoot builds the service command tree.
func NewCmdRoot(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afakt", "Run afakt services"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.Version = deps.Version
	cmd.SetVersionTemplate("{{.Version}}\n")
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return cmdutil.FlagErrorFunc(c, config.SafeFlagError(err))
	})
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)

	cmd.AddCommand(server.NewCmdServer(deps))

	return cmd
}
