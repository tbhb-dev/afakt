// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of agents: what the
// handlers of the agents API call, the workflow of a launch, and the table of launches.
package afaktserver

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/activities"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/launchrecords"
	transcripts "go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/nats"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/temporal"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/store"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/workflows"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

// sweepPause is how often [Module.Run] looks for launches without a workflow.
const sweepPause = time.Minute

var errIncomplete = errors.New(
	"agents needs a database, Temporal and the queue of its worker, the LLM profiles, " +
		"workloads, the server's project, and a log",
)

// Deps is what the module needs from the server.
type Deps struct {
	DB  *database.Handle // bound to this module
	Bus nats.Bus
	// Temporal starts the workflows of launches on TaskQueue, which is the queue of the
	// worker that gets [Module.RegisterTemporal].
	Temporal  client.Client
	TaskQueue string
	// Profiles is where a launch's LLM profile is looked up.
	Profiles app.Profiles
	// Workloads runs the agent of each launch.
	Workloads app.Workloads
	// ProjectID is the ID of the server's project.
	ProjectID string
	Log       *slog.Logger
	// Telemetry is where the module records its launches. Nil records only log lines.
	Telemetry *telemetry.Providers
}

// Module is the module of agents in the server.
type Module struct {
	bus     nats.Bus
	service app.Service
	runner  app.Runner
	log     *slog.Logger
}

// New returns the module. The server makes the tables of [Migrations] before it calls
// the module.
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.Temporal == nil || deps.TaskQueue == "" || deps.Profiles == nil ||
		deps.Workloads == nil || deps.ProjectID == "" || deps.Log == nil {
		return nil, errIncomplete
	}

	saved := store.New(deps.DB)

	records := launchrecords.New(deps.Telemetry, deps.Log)

	return &Module{
		bus: deps.Bus,
		log: deps.Log,
		service: app.Service{
			ProjectID: deps.ProjectID, Store: saved, Profiles: deps.Profiles,
			Workflows: temporal.Launches{Client: deps.Temporal, Queue: deps.TaskQueue},
			Records:   records,
			Patches:   deps.Workloads,
		},
		runner: app.Runner{
			ProjectID: deps.ProjectID, Store: saved, Workloads: deps.Workloads, Records: records,
			Log: deps.Log,
		},
	}, nil
}

// Start provisions the transcript streams. A failure is logged so the server
// and its existing launch routes can still start.
func (m *Module) Start(ctx context.Context) error {
	const streamTime = 5 * time.Second

	limited, cancel := context.WithTimeout(ctx, streamTime)
	defer cancel()

	_, err := transcripts.Open(limited, m.bus)
	if err != nil {
		m.log.ErrorContext(ctx, "couldn't set up the session transcript streams", "error", err)
	}

	return nil
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// RegisterTemporal adds the workflow of a launch and its activities to w.
func (m *Module) RegisterTemporal(w worker.Registry) {
	workflows.Register(w)
	activities.Register(w, activities.Launches{Runner: m.runner})
}

// Submit records and starts a launch, see [app.Service.Submit].
func (m *Module) Submit(ctx context.Context, launch agents.Launch) (string, error) {
	return m.service.Submit(ctx, launch)
}

// Result says how a launch ended, see [app.Service.Result].
func (m *Module) Result(ctx context.Context, launchID string) (agents.Result, error) {
	return m.service.Result(ctx, launchID)
}

// Patch returns the stored patch of a launch, see [app.Service.Patch].
func (m *Module) Patch(ctx context.Context, launchID string) ([]byte, error) {
	return m.service.Patch(ctx, launchID)
}

// Run starts the workflows of launches that have none, at once and then from time to
// time, until ctx ends.
func (m *Module) Run(ctx context.Context) error {
	ticker := time.NewTicker(sweepPause)
	defer ticker.Stop()

	said := ""

	for {
		said = m.noteSweep(ctx, said, m.service.Sweep(ctx))

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// noteSweep logs one line for each new failure of a sweep, and none for the end of the
// server. It returns what the last sweep said.
func (m *Module) noteSweep(ctx context.Context, said string, err error) string {
	switch {
	case ctx.Err() != nil:
		return said
	case err == nil:
		return ""
	case err.Error() != said:
		m.log.WarnContext(ctx, "couldn't start the workflows of agent launches, and tries again",
			"error", err)
	}

	return err.Error()
}
