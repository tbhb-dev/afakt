// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package publish defines the release-list publish command.
package publish

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/release-list/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Options is one request to publish. The signing key isn't a flag, so that it
// stays out of process lists and command logs.
type Options struct {
	Dir, Root, Release string
	Stdout, Stderr     io.Writer
	Getenv             func(string) string
}

// NewCmdPublish constructs the publish command.
func NewCmdPublish(deps factory.Factory, run func(Options) error) *cobra.Command {
	opts := Options{
		Dir: "", Root: "", Release: "",
		Stdout: deps.Stdout, Stderr: deps.Stderr, Getenv: deps.Getenv,
	}
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "publish", "Add a release to the signed list"
	cmd.Long = "Add a release to the signed list, with the Ed25519 key in RELEASE_LIST_KEY.\n" +
		"Then remove the files that no reader can still need."
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return run(opts) }

	cmd.Flags().StringVar(&opts.Dir, "dir", "", "directory of the list")
	cmd.Flags().StringVar(&opts.Root, "root", "", "root metadata file")
	cmd.Flags().StringVar(&opts.Release, "release", "", "release as a JSON file")

	for _, name := range []string{"dir", "root", "release"} {
		cobra.CheckErr(cmd.MarkFlagRequired(name))
	}

	return cmd
}
