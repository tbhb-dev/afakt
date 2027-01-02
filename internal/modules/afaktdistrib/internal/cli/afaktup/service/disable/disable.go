// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package disable implements afaktup service disable.
package disable

import (
	"context"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies what the disable command needs.
type Options struct {
	Run func(context.Context) (string, error)
}

// NewCmdDisable prints nothing.
func NewCmdDisable(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "disable updater", "Stop updating afakt by itself"
	cmd.Example = "  afaktup service disable updater"
	cmd.ValidArgs = []string{"updater"}
	cmd.Args = cli.WrapArgs(cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		_, err := opts.Run(cmd.Context())

		return err
	}

	return cmd
}
