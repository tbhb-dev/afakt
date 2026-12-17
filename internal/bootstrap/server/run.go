// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/otlp"
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/oci"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	store, err := openStore(ctx)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = store.Close() }()

	srv := startTemporal()

	registerAgents(srv, &activities.Agents{Store: store, Driver: nil, Leases: nil, Commands: nil})
	defer srv.Stop()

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
	log = log.With("temporal", srv.GetFrontendHostPort(), "namespace", srv.GetDefaultNamespace())

	echoCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		runEcho(echoCtx, log, srv)
	}()

	defer func() {
		cancel()
		<-done
	}()

	mux := http.NewServeMux()

	const maxTraceBytes = 1 << 20

	mux.Handle("POST /v1/traces", http.MaxBytesHandler(otlp.Traces(log), maxTraceBytes))

	secret := []byte(os.Getenv("AFAKT_GITHUB_WEBHOOK_SECRET"))
	mux.HandleFunc("POST /webhooks/github", webhook.GitHub(secret, func(repo, commit string) {
		log.InfoContext(ctx, "push intake", "repository", repo, "commit", commit)
	}))

	err = errors.Join(httpapi.ServeAPI(ctx, log, cfg.Port, mux), closeRegistry())
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}
