// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package config groups the configuration commands.
package config

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/config/check"
	"go.tbhb.dev/afakt/internal/cmd/afakt/config/show"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdConfig builds the configuration command group.
func NewCmdConfig(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "config", "Inspect afakt configuration"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(show.NewCmdShow(deps, show.Run), check.NewCmdCheck(deps, check.Run))

	return cmd
}
