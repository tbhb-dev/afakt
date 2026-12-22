// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package check defines the afakt config check command.
package check

import (
	"errors"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdCheck constructs the check command.
func NewCmdCheck(_ factory.Factory, run func() error) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check", "Check configuration files without starting anything"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return run() }

	return cmd
}

var errUnavailable = errors.New("afakt config check isn't available yet")

// Run reports that config check is unavailable.
func Run() error {
	return errUnavailable
}
