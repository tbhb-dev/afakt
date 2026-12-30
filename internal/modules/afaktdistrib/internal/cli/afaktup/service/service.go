// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package service implements afaktup service.
package service

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service/disable"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service/enable"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies the dependencies of the service commands.
type Options struct {
	Enable  enable.Options
	Disable disable.Options
}

// NewCmdService groups the commands for unattended updates.
func NewCmdService(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "service", "Manage unattended updates"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(enable.NewCmdEnable(opts.Enable))
	cmd.AddCommand(disable.NewCmdDisable(opts.Disable))

	return cmd
}
