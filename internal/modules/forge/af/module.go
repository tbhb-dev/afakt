// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af connects the pull request commands with Git, Bazel and the choice of
// packages to lint.
package af

import (
	"context"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/adapters/devtool"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/check"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/coverage"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/cli/af/pr/size"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/prsize"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/lintpackages"
)

// Deps supplies the process and output selection for the af command tree.
type Deps struct {
	Process cli.Process
	Mode    func() (cli.OutputMode, error)
}

// Module holds the command options for one invocation of af.
type Module struct {
	options pr.Options
}

// New connects the commands without reading the repository.
func New(deps Deps) *Module {
	process := deps.Process

	return &Module{options: pr.Options{
		Size: size.Options{
			Stdout: process.Stdout, Getenv: process.Getenv, Mode: deps.Mode,
			Measure: prsize.Measure,
		},
		Coverage: coverage.Options{Stdout: process.Stdout, Mode: deps.Mode},
		//nolint:exhaustruct_v5 // The group gives check its two parts.
		Check: check.Options{
			Stdout: process.Stdout, Stderr: process.Stderr, Getenv: process.Getenv, Mode: deps.Mode,
			Lint: func(ctx context.Context, base string) string {
				return lintpackages.Select(ctx, ".", base, process.Stderr)
			},
			Run: devtool.Run, RunTests: devtool.Test,
		},
	}}
}

// RegisterCLI adds the pull request namespace to the program.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(pr.NewCmdPR(m.options))
}
