// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package update implements afaktup update.
package update

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdUpdate prints the version that is installed afterwards.
func NewCmdUpdate(
	deps factory.Factory, run func(context.Context) (string, error),
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "update", "Move afakt and afaktup to the newest release"
	cmd.Example = "  afaktup update"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		version, err := run(cmd.Context())
		if err != nil {
			return err
		}

		_, err = fmt.Fprintln(deps.Stdout, version)
		if err != nil {
			return fmt.Errorf("write version: %w", err)
		}

		return nil
	}

	return cmd
}
