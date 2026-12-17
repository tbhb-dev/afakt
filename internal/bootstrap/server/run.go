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
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/oci"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	stopLink, err := startLink(ctx, log)
	if err != nil {
		return fmt.Errorf("start link: %w", err)
	}
	defer stopLink()

	return runServer(ctx, log, cfg)
}

func runServer(ctx context.Context, log *slog.Logger, cfg config.Config) error {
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

func startLink(ctx context.Context, log *slog.Logger) (func(), error) {
	stub := os.Getenv("AFAKT_LINK_STUB")
	if stub == "" {
		return func() {}, nil
	}

	address, stop, err := egress.Start(ctx, log, stub)
	if err != nil {
		return nil, fmt.Errorf("egress: %w", err)
	}

	log.InfoContext(ctx, "worker link listening", "address", address)

	return stop, nil
}
