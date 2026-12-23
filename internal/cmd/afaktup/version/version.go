// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package version reports the afaktup build label.
package version

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdVersion prints the stamped version without reading settings or the network.
func NewCmdVersion(deps factory.Factory, run func(io.Writer, string) error) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "version", "Print the afaktup version"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return run(deps.Stdout, deps.Version) }

	return cmd
}

// Run writes the bare build label.
func Run(out io.Writer, label string) error {
	_, err := fmt.Fprintln(out, label)
	if err != nil {
		return fmt.Errorf("write version: %w", err)
	}

	return nil
}
