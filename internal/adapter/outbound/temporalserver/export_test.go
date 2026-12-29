// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"log/slog"
	"testing"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

// StartOptions is what a launch starts its workflow with.
func StartOptions(launch agent.Launch) client.StartWorkflowOptions {
	return startOptions(launch)
}

// StartInMemory is a Temporal for one test, which stops it.
func StartInMemory(t *testing.T, version string) *Server {
	t.Helper()

	server, err := Start(t.Context(), version, "", slog.New(slog.DiscardHandler))
	if err != nil || server == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(server.Stop)

	return server
}
