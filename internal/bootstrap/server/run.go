// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	err := cfg.Server.Validate()
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	var store postgres.Store

	if cfg.PostgresURL != "" {
		store, err = postgres.Connect(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile)
	} else {
		store, err = openStore(ctx)
	}

	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = store.Close() }()

	return runServer(ctx, log, cfg, store)
}

func runServer(ctx context.Context, log *slog.Logger, cfg config.Config, sql postgres.Store) error {
	agents := &activities.Agents{
		Workloads: &activities.Workloads{Store: sql, VMProvider: nil, Leases: nil},
		Commands:  nil,
	}

	err := configureWorkloads(ctx, agents)
	if err != nil {
		return err
	}

	srv, err := startTemporal(ctx, cfg.Addresses)
	if err != nil {
		return err
	}
	defer srv.stop()

	stopAgents, err := registerAgents(srv.conn, agents)
	if err != nil {
		return err
	}
	defer stopAgents()

	bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile)
	if err != nil {
		return fmt.Errorf("start event bus: %w", err)
	}

	defer bus.Stop()

	log = log.With("service", "server", "source", cfg.Source)
	log = log.With("temporal", srv.address, "namespace", srv.namespace)

	checks := serviceChecks(cfg.Addresses, srv, sql, bus)

	err = serve(ctx, log, cfg, checks)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}

func serve(ctx context.Context, log *slog.Logger, cfg config.Config, checks httpapi.Checks) error {
	mux := http.NewServeMux()

	secret := []byte(os.Getenv("AFAKT_GITHUB_WEBHOOK_SECRET"))
	mux.HandleFunc("POST /webhooks/github", webhook.GitHub(secret, func(repo, commit string) {
		log.InfoContext(ctx, "push intake", "repository", repo, "commit", commit)
	}))

	httpapi.RegisterAPI(ctx, mux, checks)

	address := net.JoinHostPort(cfg.Server.API, strconv.Itoa(int(cfg.Port)))

	endpoints := []endpoint{{"tcp", address, mux}}
	if cfg.Server.Socket != "" {
		endpoints = append(endpoints, endpoint{"unix", cfg.Server.Socket, mux})
	}

	return serveAll(ctx, log, endpoints, checks)
}

func serviceChecks(
	cfg config.Addresses,
	srv temporalService,
	database postgres.Store,
	bus nats.Bus,
) httpapi.Checks {
	checks := httpapi.Checks{}
	if cfg.TemporalAddress != "" {
		checks["temporal"] = func(ctx context.Context) bool {
			_, err := srv.conn.CheckHealth(ctx, nil)

			return err == nil
		}
	}

	if cfg.PostgresURL != "" {
		checks["postgresql"] = database.Connected
	}

	if cfg.NATSURL != "" {
		checks["nats"] = bus.Connected
	}

	return checks
}
