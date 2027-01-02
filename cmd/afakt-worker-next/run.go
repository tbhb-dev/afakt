// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	adminapi "go.tbhb.dev/afakt/internal/httpapi/admin"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	installed "go.tbhb.dev/afakt/internal/platform/program" // program is a type here
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const moduleStopLimit = 30 * time.Second

var errModuleStopTimeout = errors.New("timed out waiting for module to stop")

type runner struct {
	name string
	done chan struct{}
	err  error
}

func startRunner(
	ctx context.Context, name string, work runnerFunc, early chan<- struct{},
) *runner {
	entry := &runner{name: name, done: make(chan struct{}), err: nil}

	go func() {
		defer close(entry.done)

		entry.err = work(ctx)

		select {
		case early <- struct{}{}:
		default:
		}
	}()

	return entry
}

func (r *runner) wait() error {
	<-r.done

	if r.err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", r.name, r.err)
}

type runtimeOptions struct {
	token     process.Token // Of this process.
	stopLimit time.Duration
	// record records the requests of the listeners.
	record *telemetry.HTTP //exhaustruct:optional
}

func defaultRuntimeOptions() runtimeOptions {
	return runtimeOptions{token: process.Self(), stopLimit: moduleStopLimit}
}

func run(ctx context.Context, proc cli.Process, mods moduleSet) int {
	return runWith(ctx, proc, mods, defaultRuntimeOptions())
}

// runWith is run with options that a test can give, such as the token of a process
// that isn't elevated.
func runWith(ctx context.Context, proc cli.Process, mods moduleSet, opts runtimeOptions) int {
	proc.Version = cmp.Or(proc.Version, "dev")

	var mode cli.OutputMode

	// First, so that afaktup keeps this version for as long as the program runs.
	err := installed.Hold(proc.Version)
	if err != nil {
		return cli.Exit(err, proc.Stderr, mode)
	}

	cfg, showVersion, err := load(proc)
	if errors.Is(err, errHelpShown) {
		return 0
	}

	if err != nil {
		return cli.Exit(err, proc.Stderr, mode)
	}

	if showVersion {
		_, err = fmt.Fprintln(proc.Stdout, proc.Version)

		return cli.Exit(errors.Join(err), proc.Stderr, mode)
	}

	log, providers, err := telemetry.Start(ctx, telemetry.Program{
		Service: programName, Version: proc.Version, Lookup: proc.LookupEnv,
		Stderr: proc.Stderr, Level: cfg.logLevel, Format: cfg.logFormat,
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("start telemetry: %w", err), proc.Stderr, mode)
	}

	// Last, so that the collector gets the records of the whole stop.
	defer providers.Stop(ctx, telemetryStopLimit)

	opts.record = providers.Requests()

	err = serve(ctx, log, cfg, proc.Version, mods, opts)

	return cli.Exit(err, proc.Stderr, mode)
}

func serve(
	ctx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	version string,
	mods moduleSet,
	opts runtimeOptions,
) error {
	// Before anything is made: the processes that the worker starts would inherit
	// the rights. No variable or flag turns this off.
	err := process.RefuseElevated(opts.token)
	if err != nil {
		return fmt.Errorf("%s doesn't run as an administrator, because the processes that it "+
			"starts for workloads would inherit the rights. Start it from a shell that isn't "+
			"elevated: %w", programName, err)
	}

	conn, err := connect(ctx, log, cfg)
	if err != nil {
		return err
	}

	prog, err := build(ctx, cfg, version, log, mods)
	if err != nil {
		conn.close()

		return err
	}

	readyCtx, stopReady := context.WithCancel(context.WithoutCancel(ctx))
	defer stopReady()

	healthSrv, err := startHealthListener(ctx, readyCtx, log, cfg, prog, opts.record)
	if err != nil {
		conn.close()

		return err
	}

	var adminSrv *httpserver.Server // Without a worker, its socket stays closed.

	if prog.worker != nil {
		adminSrv, err = startAdminListener(ctx, log, cfg, prog.worker, opts.record)
		if err != nil {
			closeListener(ctx, healthSrv)
			conn.close()

			return err
		}
	}

	return runAndStop(ctx, log, stopReady, healthSrv, adminSrv, prog, conn, opts.stopLimit)
}

// startAdminListener opens the socket of the worker's own API in its folder, which
// only the worker's account can open.
func startAdminListener(
	ctx context.Context, log *slog.Logger, cfg workerConfig, worker adminapi.Worker,
	record *telemetry.HTTP,
) (*httpserver.Server, error) {
	handler, err := adminapi.NewHandler(adminapi.Deps{
		Log: log.With("api", "admin"), Worker: worker,
	})
	if err != nil {
		return nil, fmt.Errorf("build the worker's own API: %w", err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	srv := httpserver.New(log.With("listener", "admin"), mux, httpserver.Options{
		Socket: cfg.adminSocket(), Runtime: cfg.dataDir, Record: record,
	})

	err = srv.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start the worker's own API: %w", err)
	}

	return srv, nil
}

// closeListener closes a listener that was opened and never runs.
func closeListener(ctx context.Context, srv *httpserver.Server) {
	canceled, cancel := context.WithCancel(context.WithoutCancel(ctx))
	cancel()

	_ = srv.Run(canceled)
}

func startHealthListener(
	ctx, readyCtx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	prog *program,
	record *telemetry.HTTP,
) (*httpserver.Server, error) {
	healthHandler, err := health.Handler(readyCtx, http.NotFoundHandler(), prog.checks)
	if err != nil {
		return nil, fmt.Errorf("build health handler: %w", err)
	}

	healthMux := http.NewServeMux()
	healthMux.Handle("GET /healthz", healthHandler)
	healthMux.Handle("GET /readyz", healthHandler)

	srv := httpserver.New(log.With("listener", "health"), healthMux, httpserver.Options{
		Addresses: []string{cfg.healthAddress},
		Open:      []string{"GET /healthz", "GET /readyz"},
		Record:    record,
		Frequent:  []string{"GET /healthz", "GET /readyz"},
	})

	err = srv.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start health listener: %w", err)
	}

	return srv, nil
}

// runAndStop runs the listeners and modules until ctx ends or any runner returns,
// then stops in reverse order: readiness off, the worker's own API stopped, modules
// stopped with a deadline, health stopped, and lock released.
func runAndStop(
	ctx context.Context,
	log *slog.Logger,
	stopReady context.CancelFunc,
	healthSrv, adminSrv *httpserver.Server,
	prog *program,
	conn connections,
	stopLimit time.Duration,
) error {
	base := context.WithoutCancel(ctx)
	modCtx, cancelMods := context.WithCancel(base)
	adminCtx, cancelAdmin := context.WithCancel(base)
	healthCtx, cancelHealth := context.WithCancel(base)

	early := make(chan struct{}, 1)
	healthRunner := startRunner(healthCtx, "health", healthSrv.Run, early)

	var adminRunner *runner
	if adminSrv != nil {
		adminRunner = startRunner(adminCtx, "admin", adminSrv.Run, early)
	}

	modRunners := make([]*runner, 0, len(prog.modules))
	for i, fn := range prog.modules {
		modRunners = append(
			modRunners, startRunner(modCtx, fmt.Sprintf("module-%d", i), fn, early),
		)
	}

	select {
	case <-ctx.Done():
	case <-early:
	}

	stopReady()
	cancelAdmin()

	var runErr error
	if adminRunner != nil { // A join that's under way ends first.
		runErr = adminRunner.wait()
	}

	cancelMods()

	runErr = errors.Join(runErr, waitModules(base, log, modRunners, stopLimit))

	cancelHealth()

	runErr = errors.Join(runErr, healthRunner.wait())

	conn.close()

	return runErr
}

func waitModules(
	ctx context.Context,
	log *slog.Logger,
	runners []*runner,
	limit time.Duration,
) error {
	timer := time.NewTimer(limit)
	defer timer.Stop()

	var runErr error

	for _, mod := range runners {
		select {
		case <-mod.done:
			if mod.err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("%s: %w", mod.name, mod.err))
			}
		case <-timer.C:
			log.WarnContext(ctx, "module did not stop before deadline",
				"module", mod.name, "limit", limit)

			return errors.Join(runErr, fmt.Errorf("%s: %w", mod.name, errModuleStopTimeout))
		}
	}

	return runErr
}
