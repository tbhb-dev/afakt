// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt exposes the identity module's commands to afakt.
package afakt

import (
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/client"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Deps is what afakt passes to the identity module.
type Deps struct {
	Client     func() (*sdk.Client, error)
	Invocation func() string
	Process    cli.Process
	Output     *cli.OutputFlags
}

// Module supplies the sign-in commands.
type Module struct{ deps Deps }

// New returns the identity module's CLI.
func New(deps Deps) *Module { return &Module{deps: deps} }

// RegisterCLI adds the identity commands to the root.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(auth.NewCmdAuth(create.Options{
		Client: client.Options{
			Connect: m.deps.Client, Process: m.deps.Process, Output: m.deps.Output,
		},
		Invocation: m.deps.Invocation, LoginProgram: loginProgram(m.deps.Process.Program),
	}))
}

func loginProgram(path string) string {
	switch strings.TrimSuffix(strings.ToLower(filepath.Base(path)), ".exe") {
	case "afakt-next":
		return "af-next"
	default:
		return "af"
	}
}
