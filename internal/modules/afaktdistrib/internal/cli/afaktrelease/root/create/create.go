// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create defines the afakt-release root create command.
package create

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options is one request to create a root.
type Options struct {
	Root   string
	Stdout io.Writer
	Pipe   bool
	Run    func(Options) error
}

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps Options) *cobra.Command {
	opts := deps
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create", "Make both keys and the first root file"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(*cobra.Command, []string) error { return opts.Run(opts) }

	cmd.Flags().StringVar(&opts.Root, "root", "", "new root file, such as metadata/1.root.json")
	cobra.CheckErr(cmd.MarkFlagRequired("root"))

	return cmd
}
