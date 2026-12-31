// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdog runs the command line and connects the parts of one check by
// afakt-watchdog.
package afaktwatchdog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/watchdog/internal/adapters/serverprocess"
	"go.tbhb.dev/afakt/internal/modules/watchdog/internal/adapters/watchdogrecord"
	"go.tbhb.dev/afakt/internal/modules/watchdog/internal/app"
	watchdogcli "go.tbhb.dev/afakt/internal/modules/watchdog/internal/cli/afaktwatchdog"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
	"go.tbhb.dev/afakt/internal/platform/program"
	"go.tbhb.dev/afakt/internal/platform/stackdump"
)

// A check asks the server for 5 seconds at most. A restart gets 40 seconds, and the rest
// takes far less.
const limit = time.Minute

// A check logs far fewer lines than this. Once it's done, a slow reader has this long to
// take them, and then as long again to take the error.
const mostLines, lastLines = 16, time.Second

var errLimit = errors.New("the check didn't end within " + limit.String())

// Deps supplies the dependencies of afakt-watchdog.
type Deps struct {
	// Service is the system's service manager. Without it, the module uses this system's.
	Service        service.Driver
	Stdout, Stderr io.Writer
	Version        string
	Args           []string
}

// Module runs one check by afakt-watchdog.
type Module struct {
	service        service.Driver
	stdout, stderr io.Writer
	version        string
	args           []string
}

// New constructs the module without reading files, flags, or starting goroutines.
func New(deps Deps) (*Module, error) {
	services := deps.Service
	if services == nil {
		services = service.New()
	}

	return &Module{
		service: services,
		stdout:  deps.Stdout,
		stderr:  deps.Stderr,
		version: deps.Version,
		args:    deps.Args,
	}, nil
}

// Run does one check and returns its error. It returns after a minute even if the check
// hangs, because launchd starts no second one while the first runs. A deadline in ctx
// can't do that: a call that reads or writes a file on a disk that doesn't answer never
// looks at it. The caller has to end the process then, and the check with it.
func (m *Module) Run(ctx context.Context) error {
	ended := make(chan error, 1)

	go func() { ended <- m.run(ctx) }()

	select {
	case err := <-ended:
		return err
	case <-time.After(limit):
		return errLimit
	}
}

// Exit reports err to stderr without waiting for a stuck reader, and returns the process
// status.
func (m *Module) Exit(err error) int {
	out, end := newWriter(m.stderr, 1, lastLines)
	defer end()

	var plain cli.OutputMode // The zero mode reports errors as plain text.

	return cli.Exit(err, out, plain)
}

func (m *Module) run(ctx context.Context) error {
	// Without it, afaktup could remove this version during the check.
	err := program.Hold(m.version)
	if err != nil {
		return errors.Join(err)
	}

	var (
		parsed watchdogcli.Options
		doRun  bool
	)

	cmd := watchdogcli.NewCmdRoot(watchdogcli.Deps{
		Stdout:  m.stdout,
		Stderr:  m.stderr,
		Version: m.version,
		Run: func(options watchdogcli.Options) error {
			parsed, doRun = options, true

			return nil
		},
	})
	cmd.SetArgs(m.args)

	err = cmd.ExecuteContext(ctx)
	if err != nil {
		return errors.Join(err)
	}

	if !doRun {
		return nil
	}

	return check(ctx, parsed, m.stderr, m.withService)
}

func (m *Module) withService(
	ctx context.Context, options watchdogcli.Options, log *slog.Logger,
) error {
	return errors.Join(app.Check{
		Name:    options.Service,
		Server:  serverprocess.New(options.Server),
		Service: m.service,
		Record:  watchdogrecord.New(options.Folder),
		Dumps:   stackdump.Folder(options.Folder),
		Log:     log,
	}.Run(ctx))
}

// check does one check with run. Its log goes to stderr, and nothing waits for somebody to
// read it, because the restart mustn't either.
func check(
	ctx context.Context, options watchdogcli.Options, stderr io.Writer,
	run func(context.Context, watchdogcli.Options, *slog.Logger) error,
) error {
	entries, end := newWriter(stderr, mostLines, lastLines)
	defer end()

	log := slog.New(slog.NewJSONHandler(entries, nil)).With("service", "watchdog")

	return errors.Join(run(ctx, options, log))
}
