// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const telemetryStopLimit = 5 * time.Second

// connections holds the shared resources opened before modules start and closed
// after modules, the server's worker, and the event bus have stopped.
type connections struct {
	release       func()
	hold          ownership.Hold
	db            *database.DB
	stopTelemetry func(limit time.Duration) // Nil without telemetry.
	record        *telemetry.HTTP           // Records the listeners' requests.
	workflows     workflows
}

// connect locks the data folder, opens the SQLite database with the given module
// migrations, starts telemetry, and opens Temporal.
func connect(
	ctx context.Context,
	log *slog.Logger,
	cfg serverConfig,
	version string,
	lookup func(string) (string, bool),
	migrations []fs.FS,
) (connections, error) {
	folder := sqlite.Folder{State: cfg.dataDir, Log: log}

	hold, release, err := ownership.Take(ctx, folder.Acquire, nil, false, log)
	if err != nil {
		return connections{}, fmt.Errorf("acquire data folder lock: %w", err)
	}

	// Every module's changes go into the outbox and the history, so they come first.
	sets := append([]fs.FS{events.Migrations()}, migrations...)

	database, _, err := folder.Open(ctx, sets...)
	if err != nil {
		release()

		return connections{}, fmt.Errorf("open database: %w", err)
	}

	providers, err := telemetry.New(ctx, programName, version, lookup)
	if err != nil {
		closeErr := database.Close()

		release()

		return connections{}, errors.Join(fmt.Errorf("start telemetry: %w", err), closeErr)
	}

	var unopened workflows // Until the rest is here to close after a failure.

	conn := connections{
		release: release, hold: hold, db: database, stopTelemetry: nil, workflows: unopened,
		record: providers.HTTP(),
	}
	if providers != nil {
		conn.stopTelemetry = providers.Stop
	}

	conn.workflows, err = openWorkflows(ctx, log, cfg, version)
	if err != nil {
		return connections{}, errors.Join(err, conn.close())
	}

	return conn, nil
}

// close stops Temporal, shuts down the database, flushes telemetry, and releases the
// folder lock last.
func (c connections) close() error {
	var err error

	if c.workflows.worker != nil {
		err = c.workflows.close()
	}

	if c.db != nil {
		err = errors.Join(err, c.db.Close())
	}

	if c.stopTelemetry != nil {
		c.stopTelemetry(telemetryStopLimit)
	}

	if c.release != nil {
		c.release()
	}

	return err
}
