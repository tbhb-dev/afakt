// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworker runs the command line of afakt-worker.
package afaktworker

import (
	"cmp"
	"context"

	"go.tbhb.dev/afakt/internal/bootstrap/worker"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/support/program"
)

// Main runs the worker and returns the process status.
func Main(ctx context.Context, version string, args []string, streams service.Streams) int {
	var mode cmdutil.OutputMode

	err := program.Hold(version)
	if err != nil {
		return cmdutil.Exit(err, streams.Stderr, mode)
	}

	version = cmp.Or(version, "dev")

	//nolint:contextcheck // The handler reads ctx from the command, which gets it from service.Main.
	return service.Main(ctx, service.Worker, version, args, streams,
		service.Configured(service.WorkerPort, version, streams, worker.Run(streams.LookupEnv)))
}
