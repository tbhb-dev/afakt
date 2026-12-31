// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package enable implements afaktup service enable.
package enable

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies what the enable command needs.
type Options struct {
	Stderr io.Writer
	Run    func(context.Context) (string, error)
}

// NewCmdEnable prints nothing, except for a note on standard error.
func NewCmdEnable(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "enable updater", "Update afakt every five minutes"
	cmd.Example = "  afaktup service enable updater"
	cmd.ValidArgs = []string{"updater"}
	cmd.Args = cli.WrapArgs(cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		note, err := opts.Run(cmd.Context())
		if err == nil && note != "" {
			_, _ = fmt.Fprintln(opts.Stderr, note)
		}

		return err
	}

	return cmd
}
