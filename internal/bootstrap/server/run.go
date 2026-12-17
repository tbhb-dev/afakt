// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"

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
	err := cfg.Server.Validate()
	if err != nil {
		return fmt.Errorf("%w", err)
	}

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

	err = errors.Join(serve(ctx, log, cfg), closeRegistry())
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}

func serve(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	mux := http.NewServeMux()

	const maxTraceBytes = 1 << 20

	mux.Handle("POST /v1/traces", http.MaxBytesHandler(otlp.Traces(log), maxTraceBytes))

	secret := []byte(os.Getenv("AFAKT_GITHUB_WEBHOOK_SECRET"))
	mux.HandleFunc("POST /webhooks/github", webhook.GitHub(secret, func(repo, commit string) {
		log.InfoContext(ctx, "push intake", "repository", repo, "commit", commit)
	}))

	httpapi.RegisterAPI(mux)

	address := net.JoinHostPort(cfg.Server.API, strconv.Itoa(int(cfg.Port)))

	endpoints := []endpoint{{"tcp", address, mux}}
	if cfg.Server.Socket != "" {
		endpoints = append(endpoints, endpoint{"unix", cfg.Server.Socket, mux})
	}
	// The gateway and preview proxy have no application routes yet.
	for _, addr := range []string{cfg.Server.Gateway, cfg.Server.Preview} {
		if addr != "" {
			endpoints = append(endpoints, endpoint{"tcp", addr, http.NotFoundHandler()})
		}
	}

	return serveAll(ctx, log, endpoints)
}
