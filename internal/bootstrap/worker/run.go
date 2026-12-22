// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/muxconn"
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

	if cfg.PostgresURL != "" {
		store, err := postgres.Connect(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile)
		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}
		defer func() { _ = store.Close() }()
	}

	if cfg.NATSURL != "" {
		bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile)
		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}
		defer bus.Stop()
	}

	err := httpapi.Serve(ctx, log.With("service", "worker", "source", cfg.Source), cfg.Port)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	return nil
}
