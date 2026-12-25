// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"net"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

// Temporal exports the spans it still holds in the full stop, which also closes its
// port. The short stop leaves the port open until the process ends.
func TestStopTemporal(t *testing.T) {
	// Nobody takes the spans here, and the exporter would try for seconds.
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "100") // Milliseconds.

	for exporter, full := range map[string]bool{"": false, "none": false, "otlp": true} {
		t.Run("exporter="+exporter, func(t *testing.T) {
			if exporter != "" {
				t.Setenv("OTEL_TRACES_EXPORTER", exporter)
			}

			var addresses config.Addresses

			srv, err := startTemporal(t.Context(), addresses, "test")
			requireOK(t, err)

			srv.stop()

			var dialer net.Dialer

			conn, err := dialer.DialContext(t.Context(), "tcp", srv.address)
			if err == nil {
				_ = conn.Close()
			}

			if closed := err != nil; closed != full {
				t.Fatalf("Temporal's port closed: %t, want %t (%v)", closed, full, err)
			}
		})
	}
}
