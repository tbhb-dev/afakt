// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pr groups the pull request commands.
package pr

import (
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/check"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/coverage"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/size"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies the dependencies of the pull request commands. The group gives
// check its parts, which are the other two commands.
type Options struct {
	Size     size.Options
	Coverage coverage.Options
	Check    check.Options
}

// NewCmdPR builds the pull request command group.
func NewCmdPR(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "pr", "Check pull requests"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)

	checks := opts.Check
	checks.Size, checks.Coverage = check.PartOf(opts.plainSize), check.PartOf(opts.plainCoverage)

	cmd.AddCommand(size.NewCmdSize(opts.Size), coverage.NewCmdCoverage(opts.Coverage),
		check.NewCmdCheck(checks))

	return cmd
}

func plain() (cli.OutputMode, error) {
	return cli.OutputMode{Format: cli.ModePlain, Agent: false}, nil
}

// plainSize is the size command that writes plain text to out.
func (o Options) plainSize(out io.Writer, getenv func(string) string) *cobra.Command {
	own := o.Size
	own.Stdout, own.Getenv, own.Mode = out, getenv, plain

	return size.NewCmdSize(own)
}

// plainCoverage is the coverage command that writes plain text to out.
func (o Options) plainCoverage(out io.Writer, _ func(string) string) *cobra.Command {
	own := o.Coverage
	own.Stdout, own.Mode = out, plain

	return coverage.NewCmdCoverage(own)
}
