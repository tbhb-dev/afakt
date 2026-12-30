// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdog constructs the afakt-watchdog command.
package afaktwatchdog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options are the settings of one check.
type Options struct {
	Service string         // The server's name in the service manager.
	Server  netip.AddrPort // The server's IP address and port.
	Folder  string         // The folder of the record.
}

// Deps holds what the command needs besides its options.
type Deps struct {
	Stdout, Stderr io.Writer
	Version        string // The program's version.
	Run            func(context.Context, Options) error
}

var errOptions = errors.New("it needs --service, --address and --folder")

// NewCmdRoot builds afakt-watchdog, which has no other command. It calls deps.Run with
// the options of one check.
func NewCmdRoot(deps Deps) *cobra.Command {
	var (
		options Options
		version bool
	)

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afakt-watchdog", "Check once whether the afakt server on this computer hangs"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)

	cmd.Flags().
		StringVar(&options.Service, "service", "", "the server's name in the service manager")
	cmd.Flags().StringVar(&options.Folder, "folder", "", "the folder of the record")
	cmd.Flags().
		TextVar(&options.Server, "address", options.Server, "the server's IP address and port")
	cmd.Flags().BoolVar(&version, "version", false, "print the version")
	cmd.MarkFlagsMutuallyExclusive("version", "service")
	cmd.MarkFlagsMutuallyExclusive("version", "folder")
	cmd.MarkFlagsMutuallyExclusive("version", "address")

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if version {
			_, err := fmt.Fprintln(deps.Stdout, deps.Version)

			return errors.Join(err)
		}

		if options.Service == "" || options.Folder == "" || !options.Server.IsValid() {
			return cli.FlagErrorFunc(cmd, errOptions)
		}

		return deps.Run(cmd.Context(), options)
	}

	return cmd
}
