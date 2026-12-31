// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"log/slog"
	"testing"
)

// StartInMemory is a Temporal for one test, which stops it.
func StartInMemory(t *testing.T, version string) *Server {
	t.Helper()

	server, err := Start(t.Context(), version, "", slog.New(slog.DiscardHandler))
	if err != nil || server == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(func() {
		err := server.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	return server
}
