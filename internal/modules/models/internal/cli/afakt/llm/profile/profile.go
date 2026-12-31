// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package profile groups the LLM profile commands.
package profile

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/models/internal/cli/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// NewCmdProfile builds the LLM profile command group.
func NewCmdProfile(opts create.Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "profile", "Manage LLM profiles"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(create.NewCmdCreate(opts, create.Run))

	return cmd
}
