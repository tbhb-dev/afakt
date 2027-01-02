// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af offers the identity module's sign-in commands to af.
package af

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/status"
	"go.tbhb.dev/afakt/internal/platform/agentdetect"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Deps is what af gives its identity commands.
type Deps struct {
	Process cli.Process
	Output  *cli.OutputFlags
}

// Module offers the auth command tree.
type Module struct {
	deps   Deps
	folder func() (string, error)
	marker string
}

// New constructs the module without reading the state or the system's key store.
func New(deps Deps) *Module {
	return &Module{
		deps:   deps,
		folder: func() (string, error) { return afstate.Folder(deps.Process.LookupEnv) },
		marker: afstate.WorkloadMarker,
	}
}

// RegisterCLI adds the auth namespace to af.
func (m *Module) RegisterCLI(root *cobra.Command) {
	root.AddCommand(auth.NewCmdAuth(auth.Options{
		Status: m.statusOptions(),
	}))
}

func (m *Module) statusOptions() status.Options {
	return status.Options{
		Process: m.deps.Process, Output: m.deps.Output, Inspect: m.inspect, Agent: m.agent,
		Computer: func() string {
			host, _ := os.Hostname()

			return afremote.Computer(host)
		},
		Now: time.Now,
	}
}

func (m *Module) inspect() (identity.LocalSignIn, string, error) {
	err := afstate.OutsideWorkload(m.marker)
	if err != nil {
		return identity.LocalSignIn{}, "", fmt.Errorf("check for a workload: %w", err)
	}

	folder, err := m.folder()
	if err != nil {
		return identity.LocalSignIn{}, "", fmt.Errorf("locate sign-in state: %w", err)
	}

	state := afstate.New(folder, nil)
	state.Inside(m.marker)

	return state.Inspect()
}

func (m *Module) agent() *status.Agent {
	found, ok := agentdetect.Detect(m.deps.Process.Getenv)
	if !ok {
		return nil
	}

	return &status.Agent{
		Harness: found.Harness, Session: found.Session, Subagent: found.Subagent,
		Model: found.Model, Effort: found.Effort, Surface: found.Surface,
	}
}
