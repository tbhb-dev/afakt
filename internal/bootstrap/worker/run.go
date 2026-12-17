// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	temporallog "go.temporal.io/sdk/log"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/muxconn"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run starts the worker with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	if address := os.Getenv("AFAKT_LINK_ADDRESS"); address != "" {
		session, err := muxconn.Dial(ctx, address)
		if err != nil {
			return fmt.Errorf("start link: %w", err)
		}
		defer func() { _ = session.Close() }()
	}

	if address := os.Getenv("AFAKT_TEMPORAL_ADDRESS"); address != "" {
		var opts client.Options

		opts.HostPort = address
		opts.Namespace = os.Getenv("AFAKT_TEMPORAL_NAMESPACE")
		opts.Logger = temporallog.NewStructuredLogger(log)

		conn, err := client.DialContext(ctx, opts)
		if err != nil {
			return fmt.Errorf("dial Temporal: %w", err)
		}
		defer conn.Close()

		var options worker.Options

		options.DisableWorkflowWorker = true
		compute := worker.New(conn, "compute", options)
		compute.RegisterActivity(activities.Echo)

		err = compute.Start()
		if err != nil {
			return fmt.Errorf("start compute worker: %w", err)
		}
		defer compute.Stop()
	}

	err := httpapi.Serve(ctx, log.With("service", "worker", "source", cfg.Source), cfg.Port)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	return nil
}
