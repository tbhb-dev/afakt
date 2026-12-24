// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver runs the command line of afakt-server.
package afaktserver

import (
	"cmp"
	"context"

	"go.tbhb.dev/afakt/internal/bootstrap/server"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

// Streams holds the output and the environment that Main uses.
type Streams = service.Streams

// Main runs the server and returns the process status.
func Main(ctx context.Context, version string, args []string, streams Streams) int {
	//nolint:contextcheck // The handler reads ctx from the command, which gets it from service.Main.
	return service.Main(ctx, service.Server, cmp.Or(version, "dev"), args, streams,
		service.Configured(service.ServerPort, streams, server.Run))
}
