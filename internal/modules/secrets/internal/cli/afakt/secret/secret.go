// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secret groups the commands for secrets.
package secret

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/cli/afakt/secret/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// NewCmdSecret builds the secret command group.
func NewCmdSecret(opts create.Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "secret", "Manage secrets"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(create.NewCmdCreate(opts, create.Run))

	return cmd
}
