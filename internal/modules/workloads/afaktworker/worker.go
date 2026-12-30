// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworker wires the workload module for a named worker.
package afaktworker

import (
	"context"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// Deps supplies the worker's settings and adapters.
type Deps struct {
	Name, Version, Platform string
	Reserve                 workloads.WorkerResources
	Log                     *slog.Logger
	Open                    app.Open
	Computer                app.Computer
	Hypervisor              app.Hypervisor
	Faults                  app.Faults
	Folders                 app.Folders
	Sender                  app.Sender
	Starts                  app.Starts
	Ends                    app.Ends
}

// Module runs the named worker.
type Module struct {
	reporter app.Reporter
	log      *slog.Logger
}

// New connects the worker's use cases to their adapters.
func New(deps Deps) *Module {
	gate := app.NewGate(app.Slots{}, app.FolderSlot{Folders: deps.Folders}, deps.Platform, deps.Log)

	return &Module{
		reporter: app.Reporter{
			Name:       deps.Name,
			Version:    deps.Version,
			Platform:   deps.Platform,
			Reserve:    deps.Reserve,
			Open:       deps.Open,
			Computer:   deps.Computer,
			Hypervisor: deps.Hypervisor,
			Faults:     deps.Faults,
			Folders:    deps.Folders,
			Sender:     deps.Sender,
			Starts:     deps.Starts,
			Ends:       deps.Ends,
			Gate:       gate,
			Busy:       nil,
		},
		log: deps.Log,
	}
}

// Run reports to the server and runs the starts it reserves until ctx ends.
func (m *Module) Run(ctx context.Context) error {
	m.reporter.Run(ctx, m.log)

	return nil
}
