// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt runs the service command line.
package afakt

import (
	"cmp"
	"context"
	"io"
	"os"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/bootstrap/worker"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/cliprompt"
	"go.tbhb.dev/afakt/internal/support/program"
)

// BuildInfo carries the stamped version.
type BuildInfo struct{ Version string }

// Main runs afakt and returns its process status.
func Main(ctx context.Context, build BuildInfo, args []string, stdout, stderr io.Writer) int {
	var mode cmdutil.OutputMode

	err := program.Hold(build.Version)
	if err != nil {
		return cmdutil.Exit(err, stderr, mode)
	}

	interactive := factory.Interactive(os.Stdin, stderr, os.Getenv)

	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, LookupEnv: os.LookupEnv,
		Version:     cmp.Or(build.Version, "dev"),
		StartServer: launch(service.Server), WorkerRun: worker.Run,
		LocalWorkloads: localworkload.Workloads{}, Server: newServer(),
		Prompter: prompter{cliprompt.New(os.Stdin, stderr, interactive)}, Interactive: interactive,
	})

	return root.Execute(ctx, cmd, args)
}

// newServer returns a client for the server's socket in the configuration. It reads the
// configuration once, and only when a command calls the server.
func newServer() *serverapi.Client {
	return serverapi.New(sync.OnceValues(func() (string, error) {
		// The port only matters to a server.
		cfg, err := config.LoadFlags(nil, os.LookupEnv, 0, io.Discard)

		return cfg.Server.Socket, err //nolint:wrapcheck // The client says what it's for.
	}))
}
