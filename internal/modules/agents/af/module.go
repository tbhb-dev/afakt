// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af is what the program af gets from the module agents: its commands.
package af

import (
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Deps is what af passes to the module.
type Deps struct {
	// Client returns the server's client. A command calls it when it runs.
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that runs this program against the same
	// server, for a message that a person pastes.
	Invocation func() string
	// SecretInvocation is the start of a command line that reaches the same server with
	// the program that has the secret commands.
	SecretInvocation func() string
}

// Module is the commands for agents.
type Module struct{ deps Deps }

// New returns the module.
func New(deps Deps) (*Module, error) { return &Module{deps: deps}, nil }
