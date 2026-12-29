// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package enable implements afaktup service enable.
package enable

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdEnable prints nothing, except for a note on standard error.
func NewCmdEnable(
	deps factory.Factory, run func(context.Context) (string, error),
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "enable updater", "Update afakt every five minutes"
	cmd.Example = "  afaktup service enable updater"
	cmd.ValidArgs = []string{"updater"}
	cmd.Args = cmdutil.WrapArgs(cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		note, err := run(cmd.Context())
		if err == nil && note != "" {
			_, _ = fmt.Fprintln(deps.Stderr, note)
		}

		return err
	}

	return cmd
}
