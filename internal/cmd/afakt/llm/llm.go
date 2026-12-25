// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llm groups the commands for LLM access.
package llm

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/llm/profile"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdLLM builds the LLM command group.
func NewCmdLLM(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "llm", "Manage access to LLM providers"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(profile.NewCmdProfile(deps))

	return cmd
}
