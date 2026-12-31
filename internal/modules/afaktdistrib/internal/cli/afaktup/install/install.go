// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package install implements afaktup install.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies what the install command needs.
type Options struct {
	Stdout io.Writer
	Run    func(context.Context) (string, error)
}

// NewCmdInstall constructs the install command. Run returns the installed version.
func NewCmdInstall(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "install", "Install the newest release of afakt, or repair it"
	cmd.Long = "Install or repair afakt for the current user, and print its version.\n\n" +
		"Exit status: 0 when afakt is installed, 1 on failure, 2 after an interrupt."
	cmd.Example = "  afaktup install"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		version, err := opts.Run(cmd.Context())
		if err == nil {
			_, err = fmt.Fprintln(opts.Stdout, version)
		}

		return errors.Join(err)
	}

	return cmd
}
