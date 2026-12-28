// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt runs the service command line.
package afakt

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/cliprompt"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/program"
	"go.tbhb.dev/afakt/internal/support/telemetry"
)

// flushLimit is how long the end of a command may wait for the collector.
const flushLimit = 500 * time.Millisecond

// BuildInfo carries the stamped version.
type BuildInfo struct{ Version string }

// Main runs afakt and returns its process status.
func Main(ctx context.Context, build BuildInfo, args []string, stdout, stderr io.Writer) int {
	var mode cmdutil.OutputMode

	err := program.Hold(build.Version)
	if err != nil {
		return cmdutil.Exit(err, stderr, mode)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var ask factory.Prompter

	if factory.Interactive(os.Stdin, stderr, os.Getenv) {
		session := cliprompt.New(os.Stdin, stderr, func() { cancel(new(cmdutil.CancelError)) })
		defer session.Close() // The last step, because it shows what someone pastes after it.

		ask = prompter{session}
	}

	version := cmp.Or(build.Version, "dev")

	calls, stop := record(ctx, version, os.LookupEnv)
	defer stop()

	server := newServer(version)
	redraw := factory.Animates(os.Stdin, stderr, os.Getenv)
	workloads, _ := localworkload.New(os.LookupEnv, calls, server.PullImage, redraw)

	return root.Execute(ctx, factory.Factory{
		Stdout: stdout, Stderr: stderr, LookupEnv: os.LookupEnv,
		Version:     version,
		StartServer: launch(service.Server), StartWorker: launch(service.Worker),
		LocalWorkloads: workloads, Server: server,
		Prompter: ask,
	}, args)
}

// record returns what records the calls of a command, and a function that sends the rest. If there's no collector, or
// none that works, they do nothing, and the command goes on as usual.
func record(
	ctx context.Context, version string, lookup func(string) (string, bool),
) (*faults.Telemetry, func()) {
	providers, err := telemetry.New(ctx, "afakt", version, lookup)
	if err != nil || providers == nil {
		return nil, func() {}
	}

	// After an error, it's nil.
	calls, _ := faults.NewTelemetry(providers.Tracers, providers.Meters)

	//nolint:contextcheck // A canceled command still sends what it did.
	return calls, func() { providers.Stop(flushLimit) }
}

// prompter gives the errors of a session the codes and the exit status of a command.
type prompter struct{ session *cliprompt.Session }

func (p prompter) Secret(ctx context.Context, prompt string) ([]byte, error) {
	value, err := p.session.Secret(ctx, prompt)

	switch {
	case errors.Is(err, cliprompt.ErrCanceled):
		err = new(cmdutil.CancelError)
	case errors.Is(err, cliprompt.ErrTooLong):
		err = cmdutil.NewCodeError("secret-too-large", "The input is over 32 KiB.")
	}

	return value, errors.Join(err)
}

// newServer returns this version's client for the server's socket in the configuration. It
// reads the configuration once, and only when a command calls the server.
func newServer(version string) *serverapi.Client {
	return serverapi.New(version, sync.OnceValues(func() (string, error) {
		// The port only matters to a server.
		cfg, err := config.LoadFlags(nil, os.LookupEnv, 0, io.Discard)

		return cfg.Server.Socket, err //nolint:wrapcheck // The client says what it's for.
	}))
}
