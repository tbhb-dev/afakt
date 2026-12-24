// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Run starts the server with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	return run(ctx, log, cfg, secretstore.New(), secretProviders(), dialPublic, nil)
}

// run is Run with the parts that a test replaces: the store of secret values, the
// providers that check new ones, and the way to the model provider. Without roots, it
// trusts the system's.
func run(
	ctx context.Context, log *slog.Logger, cfg config.Config,
	values port.SecretValueStore, providers map[secret.Type]port.SecretProvider,
	dial llmupstream.Dial, roots *x509.CertPool,
) error {
	err := cfg.Server.Validate()
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	lock, err := lockServer(ctx, log, cfg)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = lock.Release() }()

	return runLocked(ctx, log, cfg, lock, values, providers, dial, roots)
}

// runLocked is the part of run that needs the lock. The caller releases it.
func runLocked(
	ctx context.Context, log *slog.Logger, cfg config.Config, lock port.ServerLock,
	values port.SecretValueStore, providers map[secret.Type]port.SecretProvider,
	dial llmupstream.Dial, roots *x509.CertPool,
) error {
	secret, err := readWebhookSecret(cfg.WebhookSecretFile)
	if err != nil {
		return err
	}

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

	service, err := startSecrets(ctx, log, store, lock, values)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	creator := secrets.NewCreator(service, providers, signInHomes(ctx, log, cfg))

	// Without the lock there's no loss of it to watch, and no secret for a model request.
	if _, none := lock.(noLock); none {
		return runServer(ctx, log, cfg, store, secret, service, creator, nil)
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	stopWatch, lockErr := watchLock(ctx, cancelServe, lock, lockCheckInterval, log)
	defer stopWatch()

	gateway := newGateway(log, store, service, dial, roots)
	err = runServer(serveCtx, log, cfg, store, secret, service, creator, gateway)

	return errors.Join(err, lockErr())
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

// runServer takes no gateway from a server without a usable lock on its database.
func runServer(
	ctx context.Context,
	log *slog.Logger,
	cfg config.Config,
	sql postgres.Store,
	secret []byte,
	service *secrets.Service,
	creator *secrets.Creator,
	gateway *llmgateway.Gateway,
) error {
	srv, err := startTemporal(ctx, cfg.Addresses, cfg.Version)
	if err != nil {
		return err
	}
	defer srv.stop()

	bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile)
	if err != nil {
		return fmt.Errorf("start event bus: %w", err)
	}

	defer bus.Stop()

	log = log.With("service", "server", "source", cfg.Source)
	log = log.With("temporal", srv.address, "namespace", srv.namespace)

	checks := serviceChecks(cfg.Addresses, srv, sql, bus)

	requests := new(httpapi.Requests)
	stopModels := startModels(ctx, log, cfg, gateway, requests)
	err = serve(ctx, log, cfg, checks, secret, service, creator, requests)

	// First, because ctx goes on when serve fails by itself, and a save can take long.
	stopModels()

	// A save can outlast its request. The caller closes the database after this.
	saves, cancel := context.WithTimeout(context.WithoutCancel(ctx), secrets.SaveLimit)
	defer cancel()

	err = errors.Join(err, creator.Shutdown(saves))
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}

// serve ends when ctx does. After SIGHUP, it ends at the first moment without a
// request.
func serve(
	ctx context.Context,
	log *slog.Logger,
	cfg config.Config,
	checks httpapi.Checks,
	secret []byte,
	service *secrets.Service,
	creator *secrets.Creator,
	requests *httpapi.Requests,
) error {
	ctx, stop := drainOnHangup(ctx, requests)
	defer stop()

	mux := http.NewServeMux()

	mux.HandleFunc("POST /webhooks/github", webhook.GitHub(secret, func(repo, commit string) {
		log.InfoContext(ctx, "push intake", "repository", repo, "commit", commit)
	}))

	httpapi.RegisterAPI(ctx, mux, checks)
	httpapi.RegisterSecrets(mux, log, service, os.Geteuid())

	err := httpapi.RegisterNewSecret(ctx, mux, log, creator, defaultProject, os.Geteuid())
	if err != nil {
		return err //nolint:wrapcheck // Has what failed.
	}

	// The status route has its own mux, because its requests don't count.
	status, routes := http.NewServeMux(), http.NewServeMux()
	httpapi.RegisterStatus(status, log, cfg.Version, requests, os.Geteuid())
	routes.Handle("/api/v1/server", status)
	routes.Handle("/", requests.Count(mux))

	address := net.JoinHostPort(cfg.Server.API, strconv.Itoa(int(cfg.Port)))

	endpoints := []endpoint{{"tcp", address, routes}}

	if cfg.Server.Socket != "" {
		err = prepareFolder(cfg)
		if err != nil {
			return err
		}

		endpoints = append(endpoints, endpoint{unixNetwork, cfg.Server.Socket, routes})
	}

	return serveAll(ctx, log, endpoints, checks)
}

// drainOnHangup returns a context that also ends at the first moment without a
// request after SIGHUP. More such signals do nothing. The function that it returns
// ends the context and the watch for signals.
func drainOnHangup(
	ctx context.Context, requests *httpapi.Requests,
) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)

	// Started with nohup, the server outlives its terminal.
	if signal.Ignored(syscall.SIGHUP) {
		return ctx, cancel
	}

	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)

	go func() {
		select {
		case <-hangups:
			requests.Drain(cancel)
		case <-ctx.Done():
		}
	}()

	return ctx, func() { signal.Stop(hangups); cancel() }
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
