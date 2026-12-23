// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create defines the release-root create command.
package create

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/release-root/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Options is one request to create a root.
type Options struct {
	Root     string
	Stdout   io.Writer
	Terminal bool
}

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run func(Options) error) *cobra.Command {
	opts := Options{Root: "", Stdout: deps.Stdout, Terminal: deps.Terminal}
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create", "Make both keys and the first root file"
	cmd.Long = "Make both keys and the first root file. Pipe the private keys, as JSON on " +
		"standard output, into where they are kept."
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return run(opts) }

	cmd.Flags().StringVar(&opts.Root, "root", "", "new root file, as metadata/1.root.json of the list")
	cobra.CheckErr(cmd.MarkFlagRequired("root"))

	return cmd
}
