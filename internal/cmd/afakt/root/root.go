// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the afakt command tree.
package root

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
)

// NewCmdRoot builds the service command tree.
func NewCmdRoot(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short, cmd.Version = "afakt", "Run afakt services", deps.Version
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetVersionTemplate("{{.Version}}\n")
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)

	cmd.AddCommand(server.NewCmdServer(deps))

	return cmd
}

// Execute redacts diagnostics before reporting them, preserving usage errors and hints.
func Execute(ctx context.Context, cmd *cobra.Command) int {
	err := cmd.ExecuteContext(ctx)
	if flag, ok := errors.AsType[*cmdutil.FlagError](err); ok {
		flag.Err = config.SafeFlagError(flag.Err)
	} else if err != nil {
		err = config.SafeFlagError(err)
	}

	var mode cmdutil.OutputMode

	return cmdutil.Exit(err, cmd.ErrOrStderr(), mode)
}
