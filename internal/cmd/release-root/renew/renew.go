// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package renew defines the release-root renew command.
package renew

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/release-root/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Options is one request to renew. The root key isn't a flag, so that it stays
// out of process lists and command logs.
type Options struct {
	Root             string
	ReplaceOnlineKey bool
	Stdout           io.Writer
	Terminal         bool
	Getenv           func(string) string
}

// NewCmdRenew constructs the renew command.
func NewCmdRenew(deps factory.Factory, run func(Options) error) *cobra.Command {
	opts := Options{
		Root: "", ReplaceOnlineKey: false,
		Stdout: deps.Stdout, Terminal: deps.Terminal, Getenv: deps.Getenv,
	}
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "renew", "Write the next version of the root file"
	cmd.Long = "Write the next version of the root file beside the current one, " +
		"with the Ed25519 key in RELEASE_ROOT_KEY."
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return run(opts) }

	cmd.Flags().StringVar(&opts.Root, "root", "", "current root file")
	cmd.Flags().BoolVar(&opts.ReplaceOnlineKey, "replace-online-key", false,
		"make a new online key and write it to standard output")
	cobra.CheckErr(cmd.MarkFlagRequired("root"))

	return cmd
}
