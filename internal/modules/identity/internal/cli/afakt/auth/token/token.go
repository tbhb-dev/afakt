// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package token groups the commands for sign-in tokens.
package token

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/create"
	remove "go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/delete"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/list"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// NewCmdToken constructs the sign-in token command group.
func NewCmdToken(opts create.Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "token", "Manage sign-in tokens"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	cmd.AddCommand(
		create.NewCmdCreate(opts, create.Run),
		list.NewCmdList(opts.Client, list.Run),
		remove.NewCmdDelete(opts.Client, opts.Invocation, remove.Run),
	)

	return cmd
}
