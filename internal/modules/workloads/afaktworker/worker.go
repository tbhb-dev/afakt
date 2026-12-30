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
func New(d Deps) *Module {
	gate := app.NewGate(app.Slots{}, app.FolderSlot{Folders: d.Folders}, d.Platform, d.Log)

	return &Module{
		reporter: app.Reporter{
			Name: d.Name, Version: d.Version, Platform: d.Platform, Reserve: d.Reserve,
			Open: d.Open, Computer: d.Computer, Hypervisor: d.Hypervisor, Faults: d.Faults,
			Folders: d.Folders, Sender: d.Sender, Starts: d.Starts, Ends: d.Ends, Gate: gate,
			Busy: nil,
		},
		log: d.Log,
	}
}

// Run reports to the server and runs the starts it reserves until ctx ends.
func (m *Module) Run(ctx context.Context) error {
	m.reporter.Run(ctx, m.log)

	return nil
}
