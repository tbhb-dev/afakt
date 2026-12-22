// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package show defines the afakt config show command.
package show

import (
	"errors"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdShow constructs the show command.
func NewCmdShow(_ factory.Factory, run func([]string) error) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "show [KEY]", "Show configuration values and where they come from"
	cmd.Args = cmdutil.WrapArgs(cobra.MaximumNArgs(1))
	cmd.RunE = func(_ *cobra.Command, args []string) error { return run(args) }

	return cmd
}

var errUnavailable = errors.New("afakt config show isn't available yet")

// Run reports that config show is unavailable.
func Run([]string) error {
	return errUnavailable
}
