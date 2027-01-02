// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package auth provides the group of af sign-in commands.
package auth

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/login"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/logout"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/status"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies the three auth commands.
type Options struct {
	Login  login.Options
	Logout logout.Options
	Status status.Options
}

// NewCmdAuth constructs the auth namespace.
func NewCmdAuth(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "auth", "Manage this computer's sign-in"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	cmd.AddCommand(
		login.NewCmdLogin(opts.Login, login.Run),
		status.NewCmdStatus(opts.Status, status.Run),
		logout.NewCmdLogout(opts.Logout, logout.Run),
	)

	return cmd
}
