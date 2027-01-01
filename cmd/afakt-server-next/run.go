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
	"os"
	"slices"

	"go.tbhb.dev/afakt/internal/httpapi/system"
	webserver "go.tbhb.dev/afakt/internal/modules/web/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	installed "go.tbhb.dev/afakt/internal/platform/program" // program is a type here
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	"go.tbhb.dev/afakt/internal/platform/webroutes"
)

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

type listeners struct {
	api    *httpserver.Server
	link   *httpserver.Server
	health *httpserver.Server
	web    *webserver.Module // It opens no listener without an origin.
	// Those of the worker API and the workload API. Both are nil without the origins.
	worker, workload *httpserver.Server
	af               *afListener
}

type listener interface {
	Start(ctx context.Context) error
	Run(ctx context.Context) error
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

	log, providers, err := telemetry.Start(ctx, telemetry.Program{
		Service: programName, Version: proc.Version, Lookup: proc.LookupEnv,
		Stderr: proc.Stderr, Level: cfg.logLevel, Format: cfg.logFormat,
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("start telemetry: %w", err), proc.Stderr, mode)
	}

	// Last, so that the collector gets the records of the whole stop.
	defer providers.Stop(ctx, telemetryStopLimit)

	err = serve(ctx, log, cfg, proc.Version, providers, mods)

	return cli.Exit(err, proc.Stderr, mode)
}

func serve(
	ctx context.Context,
	log *slog.Logger,
	cfg serverConfig,
	version string,
	providers *telemetry.Providers,
	mods moduleSet,
) error {
	// Before anything opens, so that a refused address of the web UI stops the start here.
	webUI, err := newWebUI(log, cfg.web)
	if err != nil {
		return err
	}

	conn, err := connect(ctx, log, cfg, version, mods.migrations)
	if err != nil {
		return err
	}

	prog, err := build(log, cfg, version, providers, conn, mods)
	if err != nil {
		return errors.Join(err, conn.close())
	}

	prog.record = providers.Requests()

	readyCtx, stopReady := context.WithCancel(context.WithoutCancel(ctx))
	defer stopReady()

	srv, err := start(ctx, readyCtx, log, cfg, version, conn, prog, webUI)
	if err != nil {
		conn.workflows.worker.Stop() // Its activities use the bus.
		prog.bus.Stop()

		return errors.Join(err, conn.close())
	}

	return runAndStop(ctx, stopReady, srv, prog, conn)
}

// start starts the modules, then the server's worker, and opens the listeners.
func start(
	ctx, readyCtx context.Context,
	log *slog.Logger,
	cfg serverConfig,
	version string,
	conn connections,
	prog *program,
	webUI *webserver.Module,
) (listeners, error) {
	prog.checks.Ready("temporal", conn.workflows.temporal.Healthy)

	started := make([]runnerFunc, 0, len(prog.starts))

	for i, module := range prog.starts {
		err := module.start(ctx)
		if err != nil {
			return listeners{}, errors.Join(
				fmt.Errorf("start module-%d: %w", i, err),
				stopStarted(ctx, started),
			)
		}

		if module.stop != nil {
			started = append(started, module.stop)
		}
	}

	outbox := events.NewOutbox(conn.db.For("events"))
	outboxRelay := relay.New(outbox, prog.bus, log)

	err := conn.workflows.start(ctx, log, outboxRelay)
	if err != nil {
		return listeners{}, errors.Join(err, stopStarted(ctx, started))
	}

	srv, err := startListeners(ctx, readyCtx, log, cfg, version, prog, webUI)
	if err != nil {
		conn.workflows.worker.Stop() // Its activities call the modules.

		return listeners{}, errors.Join(err, stopStarted(ctx, started))
	}

	return srv, nil
}

// stopStarted stops modules whose start succeeded before a later start failed, in
// reverse order, with a canceled context.
func stopStarted(ctx context.Context, started []runnerFunc) error {
	canceled, cancel := context.WithCancel(context.WithoutCancel(ctx))
	cancel()

	var err error

	for _, stop := range slices.Backward(started) {
		err = errors.Join(err, stop(canceled))
	}

	return err
}

func startListeners(
	ctx, readyCtx context.Context,
	log *slog.Logger,
	cfg serverConfig,
	version string,
	prog *program,
	webUI *webserver.Module,
) (listeners, error) {
	afService := newAFListener(log, prog.afAPI, prog.checks, prog.record)

	healthHandler, err := health.Handler(readyCtx, http.NotFoundHandler(), prog.checks)
	if err != nil {
		return listeners{}, fmt.Errorf("build health handler: %w", err)
	}

	requests, err := registerSystemRoutes(
		readyCtx, log, version, prog.checks, prog.apiMux, prog.afAPI, webUI.Routes(),
	)
	if err != nil {
		return listeners{}, err
	}

	healthMux := http.NewServeMux()
	healthMux.Handle("GET /healthz", healthHandler)
	healthMux.Handle("GET /readyz", healthHandler)

	srv := listeners{
		api: httpserver.New(log.With("listener", "api"), prog.apiMux, httpserver.Options{
			Socket:        cfg.apiSocket(),
			Runtime:       cfg.dataDir,
			Open:          []string{"GET /api/v1/system/health", system.VersionRoute},
			WhileDraining: []string{"GET /api/v1/system/status"},
			Requests:      requests,
			BodyLimits:    prog.apiLimits,
			Record:        prog.record, Frequent: []string{"GET /api/v1/system/health"},
		}),
		link: httpserver.New(log.With("listener", "link"), prog.linkMux, httpserver.Options{
			Socket:           cfg.linkSocket(),
			Runtime:          cfg.dataDir,
			UnencryptedHTTP2: true,
			BodyLimits:       linkBodyLimits(prog.linkStreams),
			Streams:          prog.linkStreams,
			Record:           prog.record,
		}),
		health: httpserver.New(log.With("listener", "health"), healthMux, httpserver.Options{
			Addresses:  []string{cfg.healthAddress},
			PortAdvice: "choose another with --health-address",
			Open:       []string{"GET /healthz", "GET /readyz"},
			Record:     prog.record, Frequent: []string{"GET /healthz", "GET /readyz"},
		}),
		web: webUI, worker: nil, workload: nil, af: afService,
	}

	openRemote(&srv, log, prog)

	err = srv.start(ctx)

	return srv, err
}

func linkBodyLimits(streams []string) map[string]int64 {
	limits := make(map[string]int64, len(streams))
	for _, pattern := range streams {
		limits[pattern] = httpserver.NoLimit
	}

	return limits
}

// openRemote adds the listeners of the worker API and the workload API, if the
// server has them.
func openRemote(srv *listeners, log *slog.Logger, prog *program) {
	if prog.workerAPI != nil {
		srv.worker = prog.workerAPI.listener(log.With("listener", workerAPIListener), prog.record)
	}

	if prog.workloadAPI != nil {
		srv.workload = prog.workloadAPI.listener(
			log.With("listener", workloadAPIListener), prog.record,
		)
	}
}

func registerSystemRoutes(
	readyCtx context.Context,
	log *slog.Logger,
	version string,
	checks *health.Checklist,
	mux *http.ServeMux,
	afAPI *remoteAPI,
	webRoutes webroutes.Registry,
) (*httpserver.Requests, error) {
	readiness, err := checks.Readiness(readyCtx)
	if err != nil {
		return nil, fmt.Errorf("build readiness check: %w", err)
	}

	requests := new(httpserver.Requests)

	systemHandler, err := system.New(system.Deps{
		Log: log.With("api", "system"), Ready: readiness, Version: version,
		PID: os.Getpid(), Requests: requests,
	})
	if err != nil {
		return nil, fmt.Errorf("build system routes: %w", err)
	}

	systemHandler.RegisterHTTP(mux)

	if afAPI != nil {
		systemHandler.RegisterVersion(afAPI.mux)
		afAPI.limits[system.VersionRoute] = remoteAPIBody
	}

	err = systemHandler.RegisterWeb(webRoutes)
	if err != nil {
		return nil, fmt.Errorf("build web routes of the system: %w", err)
	}

	return requests, nil
}

func (srv listeners) start(ctx context.Context) error {
	var started []listener

	type listenEntry struct {
		name string
		s    listener
		hint string // What a failure to listen is about.
	}

	entries := []listenEntry{
		{"api", srv.api, ""},
		{"link", srv.link, ""},
		{"health", srv.health, ""},
		{"web", srv.web, ""},
	}
	for _, remote := range []struct {
		name, key string
		s         *httpserver.Server
	}{
		{workerAPIListener, "server.worker_api", srv.worker},
		{workloadAPIListener, "server.workload_api", srv.workload},
	} {
		if remote.s != nil {
			entries = append(entries, listenEntry{
				remote.name, remote.s,
				" (" + remote.key + "_addresses and " + remote.key + "_port)",
			})
		}
	}

	if srv.af != nil {
		entries = append(entries, listenEntry{afAPIListener, srv.af, ""})
	}

	for _, entry := range entries {
		err := entry.s.Start(ctx)
		if err != nil {
			if afService, isolated := entry.s.(*afListener); isolated && afService != nil {
				afService.log.ErrorContext(ctx, "start listener", "error", err)

				continue
			}

			closeStarted(ctx, started)

			return fmt.Errorf("start %s listener%s: %w", entry.name, entry.hint, err)
		}

		started = append(started, entry.s)
	}

	return nil
}

// optional runs a listener that the server may not have, or waits for the stop.
func optional(server *httpserver.Server) runnerFunc {
	if server != nil {
		return server.Run
	}

	return func(ctx context.Context) error {
		<-ctx.Done()

		return nil
	}
}

// closeStarted closes listeners opened by Start when a later Start fails.
// Run closes a listener's ports immediately when given a canceled context.
func closeStarted(ctx context.Context, started []listener) {
	canceled, cancel := context.WithCancel(context.WithoutCancel(ctx))
	cancel()

	for _, s := range started {
		_ = s.Run(canceled)
	}
}

// runAndStop runs listeners, modules, and the server's worker until ctx ends or any
// runner returns, then stops in reverse dependency order: readiness off, API, web, link,
// remote API listeners drained, worker stopped, modules stopped, health listener stopped, event bus
// stopped, Temporal stopped, database closed, and folder lock released. The worker stops before the modules, because
// its activities call them.
func runAndStop(
	ctx context.Context,
	stopReady context.CancelFunc,
	srv listeners,
	prog *program,
	conn connections,
) error {
	base := context.WithoutCancel(ctx)
	apiCtx, cancelAPI := context.WithCancel(base)
	linkCtx, cancelLink := context.WithCancel(base)
	workCtx, cancelWork := context.WithCancel(base)
	modCtx, cancelMods := context.WithCancel(base)
	healthCtx, cancelHealth := context.WithCancel(base)

	early := make(chan struct{}, 1)
	apiRunner := startRunner(apiCtx, "api", srv.api.Run, early)
	linkRunner := startRunner(linkCtx, "link", srv.link.Run, early)
	healthRunner := startRunner(healthCtx, "health", srv.health.Run, early)
	webRunner := startRunner(apiCtx, "web", srv.web.Run, early) // It drains with the API.
	workerRunner := startRunner(linkCtx, workerAPIListener, optional(srv.worker), early)
	workloadRunner := startRunner(linkCtx, workloadAPIListener, optional(srv.workload), early)
	afRunner := startRunner(linkCtx, afAPIListener, srv.af.Run, nil)
	workRunner := startRunner(workCtx, "temporal-worker", conn.workflows.worker.Run, early)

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
	cancelAPI()
	cancelLink()

	runErr := errors.Join(
		apiRunner.wait(), webRunner.wait(), linkRunner.wait(), workerRunner.wait(),
		workloadRunner.wait(), afRunner.wait(),
	)

	cancelWork()

	runErr = errors.Join(runErr, workRunner.wait())

	cancelMods()

	for _, mod := range modRunners {
		runErr = errors.Join(runErr, mod.wait())
	}

	cancelHealth()

	runErr = errors.Join(runErr, healthRunner.wait())

	prog.bus.Stop()

	return errors.Join(runErr, conn.close())
}
