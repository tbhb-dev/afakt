// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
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
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/oci"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/config"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	err := cfg.Server.Validate()
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	secret, err := readWebhookSecret(cfg.WebhookSecretFile)
	if err != nil {
		return err
	}

	lock, err := lockServer(ctx, log, cfg)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = lock.Release() }()

	stopLink, err := startLink(ctx, log)
	if err != nil {
		return fmt.Errorf("start link: %w", err)
	}
	defer stopLink()

	var store postgres.Store

	if cfg.PostgresURL != "" {
		store, err = postgres.Connect(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile)
	} else {
		store, err = openStore(ctx, cfg.Folders.Store)
	}

	if err != nil {
		// A stop while waiting for the database is a clean one.
		if ctx.Err() != nil {
			return nil
		}

		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = store.Close() }()

	// Without the lock, an orphaned value looks like one that another server is
	// creating, so this server leaves secrets alone.
	if _, none := lock.(noLock); none {
		return runServer(ctx, log, cfg, store, secret)
	}

	err = startSecrets(ctx, log, store, lock, secretstore.New())
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	stopWatch, lockErr := watchLock(ctx, cancelServe, lock, lockCheckInterval, log)
	defer stopWatch()

	return errors.Join(runServer(serveCtx, log, cfg, store, secret), lockErr())
}

func readWebhookSecret(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}

	// #nosec G304 -- Operator-provided secret path.
	secret, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("AFAKT_WEBHOOKS_GITHUB_SECRET_FILE: %w", err)
	}

	if trimmed, ok := bytes.CutSuffix(secret, []byte("\r\n")); ok {
		return trimmed, nil
	}

	return bytes.TrimSuffix(secret, []byte("\n")), nil
}

func runServer(
	ctx context.Context,
	log *slog.Logger,
	cfg config.Config,
	sql postgres.Store,
	secret []byte,
) error {
	provider, err := configureWorkloads(ctx, cfg.Folders.Cache)
	if err != nil {
		return err
	}

	srv, err := startTemporal(ctx, cfg.Addresses)
	if err != nil {
		return err
	}
	defer srv.stop()

	stopAgents, err := registerAgents(srv.conn, sql, provider)
	if err != nil {
		return err
	}
	defer stopAgents()

	bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile)
	if err != nil {
		return fmt.Errorf("start event bus: %w", err)
	}

	defer bus.Stop()

	addr, closeRegistry, err := oci.Start(ctx, log)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	log = log.With("service", "server", "source", cfg.Source, "registry", addr)
	log = log.With("temporal", srv.address, "namespace", srv.namespace)

	echoCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		runEcho(echoCtx, log, srv.conn)
	}()

	defer func() {
		cancel()
		<-done
	}()

	checks := serviceChecks(cfg.Addresses, srv, sql, bus)

	err = errors.Join(serve(ctx, log, cfg, checks, secret), closeRegistry())
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}

func serve(
	ctx context.Context,
	log *slog.Logger,
	cfg config.Config,
	checks httpapi.Checks,
	secret []byte,
) error {
	mux := http.NewServeMux()

	const maxTraceBytes = 1 << 20

	mux.Handle("POST /v1/traces", http.MaxBytesHandler(otlp.Traces(log), maxTraceBytes))

	mux.HandleFunc("POST /webhooks/github", webhook.GitHub(secret, func(repo, commit string) {
		log.InfoContext(ctx, "push intake", "repository", repo, "commit", commit)
	}))

	httpapi.RegisterAPI(ctx, mux, checks)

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

	return serveAll(ctx, log, endpoints, checks)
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
