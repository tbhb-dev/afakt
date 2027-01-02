// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af offers the identity module's sign-in commands to af.
package af

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/login"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/logout"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/status"
	"go.tbhb.dev/afakt/internal/platform/agentdetect"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/confirm"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/machineid"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/host"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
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
	state  func() (*afstate.State, error)
	marker string
}

// New constructs the module without reading the state or the system's key store.
func New(deps Deps) *Module {
	module := &Module{
		deps:   deps,
		folder: func() (string, error) { return afstate.Folder(deps.Process.LookupEnv) },
		state:  nil,
		marker: afstate.WorkloadMarker,
	}
	module.state = module.localState

	return module
}

// RegisterCLI adds the auth namespace to af.
func (m *Module) RegisterCLI(root *cobra.Command) {
	process := m.deps.Process
	program, admin := m.programs()

	root.AddCommand(auth.NewCmdAuth(auth.Options{
		Login:  m.loginOptions(),
		Status: m.statusOptions(),
		Logout: logout.Options{
			Process: process, Output: m.deps.Output, Program: program, Admin: admin,
			SignOut: m.end,
			End:     endRemote,
			Now:     time.Now,
		},
	}))
}

func (m *Module) programs() (string, string) {
	binary := strings.ToLower(filepath.Base(m.deps.Process.Program))
	if strings.TrimSuffix(binary, ".exe") == "af-next" {
		return "af-next", "afakt-next"
	}

	return "af", "afakt"
}

func (m *Module) loginOptions() login.Options {
	process := m.deps.Process
	program, admin := m.programs()

	return login.Options{
		Process: process, Output: m.deps.Output, Program: program, Admin: admin,
		OutsideWorkload: func() error { return afstate.OutsideWorkload(m.marker) },
		Terminal:        terminal.Open,
		DetectAgent: func() bool {
			_, found := agentdetect.Detect(process.Getenv)

			return found
		},
		Ask: func(ctx context.Context, mode cli.OutputMode, text, question string) (bool, error) {
			return confirm.Ask(ctx, process.Getenv, terminal.Open, mode, text, question)
		},
		AFID: machineid.AFID, Hostname: os.Hostname, Exchange: afremote.Exchange,
		SignIn: func(ctx context.Context, wantFile bool, exchange login.Exchange) error {
			state, err := m.state()
			if err != nil {
				return err
			}

			return state.SignIn(ctx, wantFile, exchange)
		},
	}
}

func (m *Module) localState() (*afstate.State, error) {
	folder, err := m.folder()
	if err != nil {
		return nil, fmt.Errorf("locate sign-in state: %w", err)
	}

	state := afstate.New(folder, host.New())
	state.Inside(m.marker)

	return state, nil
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

func (m *Module) end(
	ctx context.Context,
	revoke logout.EndRemote,
) (identity.LocalSignIn, error, error) {
	err := afstate.OutsideWorkload(m.marker)
	if err != nil {
		return identity.LocalSignIn{}, nil, err
	}

	state, err := m.state()
	if err != nil {
		return identity.LocalSignIn{}, nil, err
	}

	return state.SignOut(ctx, revoke)
}

func endRemote(ctx context.Context, saved identity.LocalSignIn, key spiffe.Key) error {
	return afremote.Revoke(ctx, saved, key, time.Now())
}
