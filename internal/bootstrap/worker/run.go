// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/config"
)

var errNoAgentRunner = errors.New("named agent execution is not wired yet")

// Run starts the worker with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	if cfg.WorkerName != "" {
		return errNoAgentRunner
	}

	err := httpapi.Serve(ctx, log.With("service", "worker", "source", cfg.Source), cfg.Port)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	return nil
}
