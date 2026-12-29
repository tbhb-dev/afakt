// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the afakt-watchdog command.
package root

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var errOptions = errors.New("it needs --service, --address and --folder")

// NewCmdRoot builds afakt-watchdog, which has no other command. It calls run with the
// options of one check.
func NewCmdRoot(
	deps factory.Factory, run func(context.Context, factory.Options) error,
) *cobra.Command {
	var (
		options factory.Options
		version bool
	)

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afakt-watchdog", "Check once whether the afakt server on this computer hangs"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)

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
			return cmdutil.FlagErrorFunc(cmd, errOptions)
		}

		return run(cmd.Context(), options)
	}

	return cmd
}
