// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package install implements afaktup install.
package install

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdInstall constructs the install command. Run returns the installed version.
func NewCmdInstall(
	deps factory.Factory, run func(context.Context) (string, error),
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "install", "Install the newest release of afakt, or repair it"
	cmd.Long = "Install the newest release of afakt for the current user, or repair it.\n\n" +
		"Prints the installed version.\n\n" +
		"Exit status: 0 when afakt is installed, 1 on failure, 2 after an interrupt."
	cmd.Example = "  afaktup install"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		version, err := run(cmd.Context())
		if err == nil {
			_, err = fmt.Fprintln(deps.Stdout, version)
		}

		return errors.Join(err)
	}

	return cmd
}
