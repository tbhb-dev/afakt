// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt is what the program afakt gets from the module workloads: its commands.
package afakt

import (
	"os"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Deps is what afakt passes to the module.
type Deps struct {
	// Client returns the server's client. A command calls it when it runs.
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// Worker returns the client of the worker on this computer whose folder is folder.
	Worker func(folder string) (*sdk.Client, error)
	// WorkerFolderVariable names that folder when --data-dir doesn't, as the worker's
	// program reads it.
	WorkerFolderVariable string
	// Terminal opens the terminal that the person is at, to ask a question there.
	Terminal func() (keyboard, screen *os.File, err error)
	// ServerFlags returns the flags that a person gave to name the server, as a shell
	// reads them and with a space before them, or nothing.
	ServerFlags func() string
}

// Module is the commands for workloads and workers.
type Module struct{ deps Deps }

// New returns the module.
func New(deps Deps) (*Module, error) { return &Module{deps: deps}, nil }
