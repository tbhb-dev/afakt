// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"log/slog"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/config"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	err := checkStore(ctx)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	srv := startTemporal()
	defer srv.Stop()

	err = httpapi.ServeAPI(ctx, log.With("service", "server", "source", cfg.Source), cfg.Port)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}
