// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt is what the program afakt gets from the module secrets: its commands.
package afakt

import (
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Deps is what afakt passes to the module.
type Deps struct {
	// Client returns the server's client. A command calls it when it runs.
	Client func() (*sdk.Client, error)
	// Invocation returns the start of a command line that runs afakt against the same
	// server, for a command that a message recommends.
	Invocation func() string
	// WorkloadInvocation returns the start of a command line that runs af against the
	// same server, for a workload command that a message recommends.
	WorkloadInvocation func() string
	Process            cli.Process
	Output             *cli.OutputFlags
	// Prompter asks for a secret's value at a terminal.
	Prompter *cliprompt.Session
}

// Module is the commands for secrets.
type Module struct{ deps Deps }

// New returns the module.
func New(deps Deps) (*Module, error) { return &Module{deps: deps}, nil }
