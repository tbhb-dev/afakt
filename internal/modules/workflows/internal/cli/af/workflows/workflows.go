// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workflows provides the workflow command group.
package workflows

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// NewCmdWorkflows builds the workflow command group.
func NewCmdWorkflows() *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "workflows"
	cmd.Short = "Workflow commands"
	cmd.Long = "There are no workflow commands yet."
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }

	return cmd
}
