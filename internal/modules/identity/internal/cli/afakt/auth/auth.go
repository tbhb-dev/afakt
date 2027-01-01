// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package auth groups the server's sign-in commands.
package auth

import (
	"github.com/spf13/cobra"

	remove "go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/delete"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/list"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// NewCmdAuth constructs the sign-in command group.
func NewCmdAuth(opts create.Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "auth", "Manage sign-ins"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	cmd.AddCommand(
		token.NewCmdToken(opts),
		list.NewCmdList(opts.Client, list.Run),
		remove.NewCmdDelete(opts.Client, remove.Run),
	)

	return cmd
}
