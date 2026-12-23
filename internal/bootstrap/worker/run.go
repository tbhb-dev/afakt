// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	temporallog "go.temporal.io/sdk/log"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/muxconn"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

const (
	// databaseWait bounds how long a worker waits for the server to migrate.
	databaseWait = time.Minute
	// A stop gives the jobs jobLimit to finish, then jobUnwind to end once
	// canceled. The service managers in deploy/worker wait longer than both.
	jobLimit  = 45 * time.Second
	jobUnwind = 10 * time.Second
)

// Run starts the worker with its resolved configuration. When ctx ends, the
// worker takes no new jobs, gives the running ones 45 seconds, cancels the rest so
// that Temporal retries them, and returns once none are left or with an error
// after another 10 seconds if a job ignores cancellation.
//
//coverage:ignore Only the built binary calls it, as a process of its own.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	return run(ctx, log, cfg, jobs{
		limit: jobLimit, unwind: jobUnwind,
		register: func(registry worker.Worker) { registry.RegisterActivity(activities.Echo) },
	})
}

func run(ctx context.Context, log *slog.Logger, cfg config.Config, work jobs) error {
	var result error

	if address := os.Getenv("AFAKT_LINK_ADDRESS"); address != "" {
		session, err := muxconn.Dial(ctx, address)
		if err != nil {
			return fmt.Errorf("start link: %w", err)
		}
		defer closeAfterDrain(&result, func() { _ = session.Close() })
	}

	if cfg.PostgresURL != "" {
		err := postgres.Await(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile, databaseWait)
		// A stop while waiting is a clean one.
		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}
	}

	if cfg.NATSURL != "" {
		bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile)
		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}
		defer closeAfterDrain(&result, bus.Stop)
	}

	result = serve(ctx, log, cfg, work)

	return result
}

func serve(ctx context.Context, log *slog.Logger, cfg config.Config, work jobs) error {
	var result error

	drain := func() error { return nil }

	if address := cfg.TemporalAddress; address != "" {
		var opts client.Options

		opts.HostPort = address
		opts.Namespace = cfg.TemporalNamespace
		opts.Logger = temporallog.NewStructuredLogger(log)

		conn, err := client.DialContext(ctx, opts)
		if err != nil {
			return fmt.Errorf("dial Temporal: %w", err)
		}
		defer closeAfterDrain(&result, conn.Close)

		drain, err = work.take(ctx, log, conn)
		if err != nil {
			return err
		}
	}

	// A failed listener stops the worker too.
	ctx, cancel := context.WithCancel(ctx)
	drained := make(chan error, 1)

	go func() {
		<-ctx.Done()
		// The next signal gets its default action, which ends the process at once.
		signal.Reset(os.Interrupt, syscall.SIGTERM)

		drained <- drain()
	}()

	err := httpapi.Serve(ctx, log.With("service", "worker", "source", cfg.Source), cfg.Port)

	cancel()

	result = errors.Join(err, <-drained)
	if result != nil {
		return fmt.Errorf("worker: %w", result)
	}

	return nil
}

// A stuck job may still hold or use a connection. Let process exit close it.
func closeAfterDrain(result *error, closeConnection func()) {
	if !errors.Is(*result, errStuck) {
		closeConnection()
	}
}
