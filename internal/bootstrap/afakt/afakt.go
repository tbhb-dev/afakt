// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt puts together what the commands of afakt call: the workloads on this
// computer, and the server.
package afakt

import (
	"io"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// New returns the service for local workloads, and this version's client for the server's
// socket in the configuration. The client reads the configuration once, and only when a
// command calls the server. lookup finds the settings in the environment. Without
// telemetry, nobody records the calls of an image fetch. redraw lets a start overwrite its
// line of progress, for a person who watches it.
func New(
	version string, lookup func(string) (string, bool), telemetry *faults.Telemetry, redraw bool,
) (app.Service, *serverapi.Client) {
	server := serverapi.New(version, sync.OnceValues(func() (string, error) {
		// The port only matters to a server.
		cfg, err := config.LoadFlags(nil, lookup, 0, io.Discard)

		return cfg.Server.Socket, err //nolint:wrapcheck // The client says what it's for.
	}))
	workloads, _ := localworkload.New(lookup, telemetry, server.PullImage, redraw)

	return workloads, server
}
