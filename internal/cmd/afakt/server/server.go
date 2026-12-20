// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package server groups server commands.
package server

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server/healthcheck"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server/start"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdServer registers the server commands.
func NewCmdServer(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "server", "Manage the afakt server"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	cmd.AddCommand(start.NewCmdStart(deps, deps.ServerRun))
	cmd.AddCommand(healthcheck.NewCmdHealthcheck(deps, healthcheck.Run))

	return cmd
}
