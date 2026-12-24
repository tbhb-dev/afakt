// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt runs the service command line.
package afakt

import (
	"cmp"
	"context"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/bootstrap/server"
	"go.tbhb.dev/afakt/internal/bootstrap/worker"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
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

	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, LookupEnv: os.LookupEnv,
		Version: cmp.Or(build.Version, "dev"), ServerRun: server.Run, ServerTry: server.Try,
		WorkerRun: worker.Run, LocalWorkloads: localworkload.Workloads{},
	})

	return root.Execute(ctx, cmd, args)
}
