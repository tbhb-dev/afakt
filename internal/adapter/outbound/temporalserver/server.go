// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"go.temporal.io/sdk/worker"
	"go.temporal.io/server/temporaltest"
)

// Server owns the embedded service, its clients and its workers.
type Server = temporaltest.TestServer

// Start runs Temporal on loopback with an isolated in-memory SQLite store.
// Its workers report version as their build.
func Start(version string) *Server {
	// Without a name, the first worker reads and hashes the whole program to make
	// one. Temporal has workers of its own, so the name has to come first.
	worker.SetBinaryChecksum(version)

	return temporaltest.NewServer()
}
