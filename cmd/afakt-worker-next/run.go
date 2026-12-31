// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	installed "go.tbhb.dev/afakt/internal/platform/program" // program is a type here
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
	probe     probeTiming
	stopLimit time.Duration
}

func defaultRuntimeOptions() runtimeOptions {
	return runtimeOptions{
		token:     process.Self(),
		probe:     defaultProbeTiming(),
		stopLimit: moduleStopLimit,
	}
}

func run(ctx context.Context, proc cli.Process, mods moduleSet) int {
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

	log := newLogger(proc.Stderr, cfg.logLevel, cfg.logFormat)

	err = serve(ctx, log, cfg, proc.Version, proc.LookupEnv, mods, defaultRuntimeOptions())

	return cli.Exit(err, proc.Stderr, mode)
}

func newLogger(out io.Writer, level slog.Level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{AddSource: false, Level: level, ReplaceAttr: nil}

	if format == "text" {
		return slog.New(slog.NewTextHandler(out, opts))
	}

	return slog.New(slog.NewJSONHandler(out, opts))
}

func serve(
	ctx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	version string,
	lookup func(string) (string, bool),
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

	conn, err := connect(ctx, log, cfg, version, lookup, opts.probe)
	if err != nil {
		return err
	}

	prog, err := build(ctx, cfg, version, log, conn, mods)
	if err != nil {
		conn.close()

		return err
	}

	readyCtx, stopReady := context.WithCancel(context.WithoutCancel(ctx))
	defer stopReady()

	healthSrv, err := startHealthListener(ctx, readyCtx, log, cfg, prog)
	if err != nil {
		conn.close()

		return err
	}

	return runAndStop(ctx, log, stopReady, healthSrv, prog, conn, opts.stopLimit)
}

func startHealthListener(
	ctx, readyCtx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	prog *program,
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
	})

	err = srv.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start health listener: %w", err)
	}

	return srv, nil
}

// runAndStop runs the health listener, server link probe, and modules until ctx ends
// or any runner returns, then stops in reverse order: readiness off, modules stopped
// with a deadline, probe stopped, health stopped, telemetry flushed, and lock released.
func runAndStop(
	ctx context.Context,
	log *slog.Logger,
	stopReady context.CancelFunc,
	healthSrv *httpserver.Server,
	prog *program,
	conn connections,
	stopLimit time.Duration,
) error {
	base := context.WithoutCancel(ctx)
	modCtx, cancelMods := context.WithCancel(base)
	probeCtx, cancelProbe := context.WithCancel(base)
	healthCtx, cancelHealth := context.WithCancel(base)

	early := make(chan struct{}, 1)
	healthRunner := startRunner(healthCtx, "health", healthSrv.Run, early)
	probeRunner := startRunner(probeCtx, "server-link", func(pCtx context.Context) error {
		return conn.link.run(pCtx, log.With("component", "server-link"))
	}, early)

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
	cancelMods()

	runErr := waitModules(base, log, modRunners, stopLimit)

	cancelProbe()

	runErr = errors.Join(runErr, probeRunner.wait())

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
