// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package service implements afaktup service.
package service

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/service/disable"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/service/enable"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdService groups the commands for unattended updates.
func NewCmdService(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "service", "Manage unattended updates"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(enable.NewCmdEnable(deps, deps.EnableUpdater))
	cmd.AddCommand(disable.NewCmdDisable(deps, deps.DisableUpdater))

	return cmd
}
