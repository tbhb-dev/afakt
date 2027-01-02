// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworker wires the workload module for a worker.
package afaktworker

import (
	"context"
	"log/slog"
	"time"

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
	Faults            app.WorkerFaults
	Folders           app.Folders
	// Member joins a server and keeps the certificate, and Dial makes the client of
	// a session.
	Member app.Membership
	Dial   app.Dial
	// ReportInterval is [app.Reporter.Interval].
	//exhaustruct:optional
	ReportInterval time.Duration
}

// Module runs the worker: it starts without a server, joins while it runs, and
// answers what its own API asks.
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
			Busy:       nil,
			Interval:   deps.ReportInterval,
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
