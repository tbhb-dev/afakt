// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import "go.temporal.io/server/temporaltest"

// Server owns the embedded service, its clients and its workers.
type Server = temporaltest.TestServer

// Start runs Temporal on loopback with an isolated in-memory SQLite store.
func Start() *Server {
	return temporaltest.NewServer()
}
