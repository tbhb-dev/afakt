// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package server groups server commands.
package server

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server/healthcheck"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server/start"
)

// NewCmdServer registers the server commands.
func NewCmdServer(deps factory.Factory) *cobra.Command {
	cmd := start.NewCmdStart(deps, deps.ServerRun, deps.ServerTry)
	cmd.Use = "server"
	cmd.AddCommand(start.NewCmdStart(deps, deps.ServerRun, deps.ServerTry))
	cmd.AddCommand(healthcheck.NewCmdHealthcheck(deps, healthcheck.Run))

	return cmd
}
