// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package publish defines the afakt-release list publish command.
package publish

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options is one request to publish. The signing key isn't a flag, so that it
// stays out of process lists and command logs.
type Options struct {
	Dir, Root, Release string
	Platforms          []string
	Stdout, Stderr     io.Writer
	Getenv             func(string) string
	Run                func(Options) error
}

// NewCmdPublish constructs the publish command.
func NewCmdPublish(deps Options) *cobra.Command {
	opts := deps
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "publish", "Add a release to the signed list"
	cmd.Long = "Add a release to the signed list, with the Ed25519 key in RELEASE_LIST_KEY.\n" +
		"Then remove the files that no reader can still need."
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return opts.Run(opts) }

	cmd.Flags().StringVar(&opts.Dir, "dir", "", "directory of the list")
	cmd.Flags().StringVar(&opts.Root, "root", "", "root metadata file")
	cmd.Flags().StringVar(&opts.Release, "release", "", "release as a JSON file")
	cmd.Flags().StringArrayVar(&opts.Platforms, "platform", nil,
		"required release platform (repeat for each platform, defaults to afakt's four)")

	for _, name := range []string{"dir", "root", "release"} {
		cobra.CheckErr(cmd.MarkFlagRequired(name))
	}

	return cmd
}
