// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package renew defines the release-list renew command.
package renew

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/release-list/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Options is one request to renew. As for publish, the key isn't a flag.
type Options struct {
	Dir, Root, PreviousRoot string
	Stdout, Stderr          io.Writer
	Getenv                  func(string) string
}

// NewCmdRenew constructs the renew command.
func NewCmdRenew(deps factory.Factory, run func(Options) error) *cobra.Command {
	opts := Options{
		Dir: "", Root: "", PreviousRoot: "",
		Stdout: deps.Stdout, Stderr: deps.Stderr, Getenv: deps.Getenv,
	}
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "renew", "Sign the list again before it expires"
	cmd.Long = "Sign the list again before it expires, with the Ed25519 key in RELEASE_LIST_KEY.\n" +
		"Then remove the files that no reader can still need."
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return run(opts) }

	cmd.Flags().StringVar(&opts.Dir, "dir", "", "directory of the list")
	cmd.Flags().StringVar(&opts.Root, "root", "", "root metadata file")
	cmd.Flags().StringVar(&opts.PreviousRoot, "previous-root", "",
		"once after the online key was replaced: the root version right before --root")

	for _, name := range []string{"dir", "root"} {
		cobra.CheckErr(cmd.MarkFlagRequired(name))
	}

	return cmd
}
