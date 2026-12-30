// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Temporal runs only in the server. This file opens it, runs the server's own worker on
// it, and runs the outbox relay on that worker.

package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/temporalworker"
)

const (
	// The embedded Temporal keeps its history below the data folder.
	temporalDirName = "temporal"

	temporalAddressFlag   = "temporal-address"
	temporalNamespaceFlag = "temporal-namespace"
	temporalAddressEnv    = "AFAKT_TEMPORAL_ADDRESS"
	temporalNamespaceEnv  = "AFAKT_TEMPORAL_NAMESPACE"
)

func addTemporalFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.String(
		temporalAddressFlag, "",
		"Address of an outside Temporal ("+temporalAddressEnv+")",
	)
	flags.String(
		temporalNamespaceFlag, "",
		"Namespace of an outside Temporal ("+temporalNamespaceEnv+")",
	)
}

// temporalSettings returns the address and the namespace of an outside Temporal. Without
// an address, the server runs its own.
func temporalSettings(
	cmd *cobra.Command, lookup func(string) (string, bool),
) (string, string) {
	setting := func(flag, env string) string {
		value := cmd.Flags().Lookup(flag)

		return pickValue(value.Changed, value.Value.String(), env, lookup, "")
	}

	return setting(temporalAddressFlag, temporalAddressEnv),
		setting(temporalNamespaceFlag, temporalNamespaceEnv)
}

// workflows is the server's Temporal and its worker.
type workflows struct {
	temporal temporalserver.Running
	worker   *temporalworker.Worker
}

// openWorkflows opens the embedded Temporal, or dials the outside one, and makes the
// server's worker on it. The worker takes no work before it starts.
func openWorkflows(
	ctx context.Context, log *slog.Logger, cfg serverConfig, version string,
) (workflows, error) {
	folder := filepath.Join(cfg.dataDir, temporalDirName)

	if cfg.temporalAddress == "" {
		err := privatefolder.Prepare(ctx, log, folder, "Temporal's history")
		if err != nil {
			return workflows{}, fmt.Errorf("prepare Temporal's folder: %w", err)
		}
	}

	temporal, err := temporalserver.Open(
		ctx, cfg.temporalAddress, cfg.temporalNamespace, version, folder, log,
	)
	if err != nil {
		return workflows{}, fmt.Errorf("open Temporal: %w", err)
	}

	return workflows{
		temporal: temporal,
		worker:   temporalworker.New(temporal.Client, version),
	}, nil
}

// close stops the worker, if it still runs, and then Temporal.
func (w workflows) close() {
	w.worker.Stop()
	w.temporal.Stop()
}

// outboxRelay sets up the stream of change events, and registers with the worker the
// relay that publishes the outbox to it. The bus is the server's own, so a stream that
// can't be set up is a fault of the data folder, and the server doesn't start.
func (w workflows) outboxRelay(
	ctx context.Context, log *slog.Logger, db *database.DB, bus nats.Bus,
) error {
	publisher := relay.New(events.NewOutbox(db.For("events")), bus, log)

	err := publisher.SetUpStream(ctx)
	if err != nil {
		return fmt.Errorf("start the outbox relay: %w", err)
	}

	publisher.Register(w.worker)

	return nil
}

// start starts the worker, and then the relay on it. Everything has to be registered.
func (w workflows) start(ctx context.Context, log *slog.Logger) error {
	err := w.worker.Start()
	if err != nil {
		return fmt.Errorf("start the server's worker: %w", err)
	}

	err = relay.Start(ctx, w.temporal.Client, temporalworker.Queue)
	if err != nil {
		return fmt.Errorf("start the server's workflows: %w", err)
	}

	log.InfoContext(ctx, "the server's worker runs",
		"temporal", w.temporal.Address(), "namespace", w.temporal.Namespace(),
		"task_queue", temporalworker.Queue)

	return nil
}
