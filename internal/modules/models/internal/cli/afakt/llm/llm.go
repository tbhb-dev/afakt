// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llm groups the commands for LLM access.
package llm

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/models/internal/cli/afakt/llm/profile"
	"go.tbhb.dev/afakt/internal/modules/models/internal/cli/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// NewCmdLLM builds the LLM command group.
func NewCmdLLM(opts create.Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "llm", "Manage access to LLM providers"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(profile.NewCmdProfile(opts))

	return cmd
}
