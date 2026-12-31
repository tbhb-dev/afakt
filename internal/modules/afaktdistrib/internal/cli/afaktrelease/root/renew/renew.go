// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package renew defines the afakt-release root renew command.
package renew

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options is one request to renew. The root key isn't a flag, so that it stays
// out of process lists and command logs.
type Options struct {
	Root                   string
	ReplaceOnlineKey, Pipe bool
	Stdout                 io.Writer
	Getenv                 func(string) string
	Run                    func(Options) error
}

// NewCmdRenew constructs the renew command.
func NewCmdRenew(deps Options) *cobra.Command {
	opts := deps
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "renew", "Write the next version of the root file"
	cmd.Long = "Write the next root file beside this one, with the key in RELEASE_ROOT_KEY."
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return opts.Run(opts) }

	cmd.Flags().StringVar(&opts.Root, "root", "", "current root file")
	cmd.Flags().BoolVar(&opts.ReplaceOnlineKey, "replace-online-key", false,
		"name a new online key, and write it to standard output, which must be a pipe")
	cobra.CheckErr(cmd.MarkFlagRequired("root"))

	return cmd
}
