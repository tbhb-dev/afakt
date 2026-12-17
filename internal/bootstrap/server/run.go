// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/otlp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/oci"
	"go.tbhb.dev/afakt/internal/config"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	err := checkStore(ctx)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	bus, err := nats.Start()
	if err != nil {
		return fmt.Errorf("start event bus: %w", err)
	}

	defer bus.Stop()

	addr, closeRegistry, err := oci.Start(ctx, log)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	log = log.With("service", "server", "source", cfg.Source, "registry", addr)

	err = errors.Join(httpapi.ServeAPI(ctx, log, cfg.Port, otlp.Traces(log)), closeRegistry())
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}
