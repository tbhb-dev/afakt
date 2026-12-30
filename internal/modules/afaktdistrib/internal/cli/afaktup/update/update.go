// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package update implements afaktup update.
package update

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies what the update command needs.
type Options struct {
	Stdout io.Writer
	Run    func(context.Context) (string, error)
}

// NewCmdUpdate prints the version that is installed afterwards.
func NewCmdUpdate(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "update", "Move afakt and afaktup to the newest release"
	cmd.Example = "  afaktup update"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		version, err := opts.Run(cmd.Context())
		if err != nil {
			return err
		}

		_, err = fmt.Fprintln(opts.Stdout, version)
		if err != nil {
			return fmt.Errorf("write version: %w", err)
		}

		return nil
	}

	return cmd
}
