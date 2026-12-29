// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agent groups the commands for agent runs.
package agent

import (
	"github.com/spf13/cobra"

	checkcommand "go.tbhb.dev/afakt/internal/cmd/af/agent/check-command"
	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdAgent constructs the agent command group.
func NewCmdAgent(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "agent", "Check agent actions"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(checkcommand.NewCmdCheckCommand(deps, deps.Refusal))

	return cmd
}
