// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package profile groups the LLM profile commands.
package profile

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdProfile builds the LLM profile command group.
func NewCmdProfile(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "profile", "Manage LLM profiles"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(create.NewCmdCreate(deps, create.Run))

	return cmd
}
