// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af connects the knowledge base commands with Git, Markdown and CUE.
package af

import (
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/gitsnapshot"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbcue"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbmarkdown"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/app"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/assemble"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/check"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/export"
	generateid "go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/generate-id"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/query"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
)

// Deps supplies the process and output selection for the af command tree.
type Deps struct {
	Process cli.Process
	Mode    func() (cli.OutputMode, error)
}

// Module holds the command options for one invocation of af.
type Module struct {
	options kb.Options
}

// New connects the reader and the rules without reading the checkout.
func New(deps Deps) (*Module, error) {
	reader := app.NewReader(gitsnapshot.Sources{}, kbmarkdown.Parsers{}, kbcue.Schemas{})

	rules, err := lint.NewSet(lint.All()...)
	if err != nil {
		return nil, err
	}

	process := deps.Process

	return &Module{options: kb.Options{
		Assemble: assemble.Options{
			Stdout: process.Stdout,
			Getenv: process.Getenv,
			Mode:   deps.Mode,
			Run:    reader.Assemble,
		},
		Check: check.Options{
			Stdout: process.Stdout, Getenv: process.Getenv, Mode: deps.Mode, Load: reader.Load,
			Changed: reader.Changed, Rules: rules,
		},
		Query: query.Options{
			Stdout: process.Stdout,
			Getenv: process.Getenv,
			Mode:   deps.Mode,
			Run:    reader.Query,
		},
		Export: export.Options{
			Stdout: process.Stdout,
			Stderr: process.Stderr,
			Getenv: process.Getenv,
			Mode:   deps.Mode,
			Run:    reader.Export,
		},
		GenerateID: generateid.Options{
			Stdout:  process.Stdout,
			Mode:    deps.Mode,
			Now:     time.Now,
			IDBytes: idbytes.New,
		},
	}}, nil
}

// RegisterCLI adds the knowledge base namespace to the program.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(kb.NewCmdKB(m.options))
}
