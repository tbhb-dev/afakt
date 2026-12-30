// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Temporal runs only in the server. This file opens it, and runs the server's own worker
// on it.

package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

const (
	// The embedded Temporal keeps its history below the data folder.
	temporalDirName = "temporal"

	temporalAddressFlag   = "temporal-address"
	temporalNamespaceFlag = "temporal-namespace"
	temporalAddressEnv    = "AFAKT_NEXT_TEMPORAL_ADDRESS"
	temporalNamespaceEnv  = "AFAKT_NEXT_TEMPORAL_NAMESPACE"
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
	worker   *serverWorker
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
		worker:   newServerWorker(ctx, temporal.Client, version),
	}, nil
}

// close stops the worker, if it still runs, and then Temporal.
func (w workflows) close() {
	w.worker.Stop()
	w.temporal.Stop()
}

// start registers the relay, starts the worker, and starts the relay's workflow.
func (w workflows) start(ctx context.Context, log *slog.Logger, outbox relay.Relay) error {
	const setUpLimit = 5 * time.Second
	limited, cancel := context.WithTimeout(ctx, setUpLimit)

	err := outbox.SetUpStream(limited)
	cancel()

	if err != nil {
		log.ErrorContext(ctx, "set up the outbox stream", "error", err)
	}

	outbox.Register(w.worker)

	err = w.worker.Start()
	if err != nil {
		return fmt.Errorf("start the server's worker: %w", err)
	}

	log.InfoContext(ctx, "the server's worker runs",
		"temporal", w.temporal.Address(), "namespace", w.temporal.Namespace(),
		"task_queue", serverQueue)

	return relay.Start(ctx, w.temporal.Client, serverQueue)
}
