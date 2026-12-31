// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworker wires the workload module for a worker.
package afaktworker

import (
	"context"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// Deps supplies the worker's settings and adapters.
type Deps struct {
	Version, Platform string
	Reserve           workloads.WorkerResources
	Log               *slog.Logger
	Open              app.Open
	Computer          app.Computer
	Hypervisor        app.Hypervisor
	// ModelLink says that the worker has the server's link.sock, which a workload
	// with a model account needs.
	ModelLink bool //exhaustruct:optional
	Faults    app.WorkerFaults
	Folders           app.Folders
	// Member joins a server and keeps the certificate, and Dial makes the client of
	// a session.
	Member app.Membership
	Dial   app.Dial
}

// Module runs the worker: it starts without a server, joins and leaves while it
// runs, and answers what its own API asks.
type Module struct {
	*app.Station

	reporter app.Reporter
	log      *slog.Logger
}

// New connects the worker's use cases to their adapters.
func New(deps Deps) *Module {
	gate := app.NewGate(app.Slots{}, app.FolderSlot{Folders: deps.Folders}, deps.Platform, deps.Log)
	relay := new(app.Relay)
	station := app.NewStation(
		deps.Member, app.About(deps.Version, deps.Platform, deps.Hypervisor), deps.Dial,
		relay, deps.Folders, deps.Log,
	)

	return &Module{
		Station: station,
		reporter: app.Reporter{
			Version:    deps.Version,
			Platform:   deps.Platform,
			Reserve:    deps.Reserve,
			Open:       deps.Open,
			Computer:   deps.Computer,
			Hypervisor: deps.Hypervisor,
			Faults:     deps.Faults,
			Folders:    deps.Folders,
			Serve:      station.Serve,
			Sender:     relay,
			Instances:  relay,
			Ends:       relay,
			Gate:       gate,
			ModelLink:  deps.ModelLink,
			Busy:       nil,
		},
		log: deps.Log,
	}
}

// Run runs the instances that the worker has, and reports to its server while it has
// one, until ctx ends.
func (m *Module) Run(ctx context.Context) error {
	m.reporter.Run(ctx, m.log)

	return nil
}
