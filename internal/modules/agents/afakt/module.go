// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt is what the program afakt gets from the module agents: its commands.
package afakt

import (
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Deps is what afakt passes to the module.
type Deps struct {
	// Client returns the server's client. A command calls it when it runs.
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that runs this program against the same
	// server, for a message that a person pastes.
	Invocation func() string
	// WorkloadInvocation is the same for af, which has the workload commands.
	WorkloadInvocation func() string
}

// Module is the commands for agents.
type Module struct{ deps Deps }

// New returns the module.
func New(deps Deps) (*Module, error) { return &Module{deps: deps}, nil }
