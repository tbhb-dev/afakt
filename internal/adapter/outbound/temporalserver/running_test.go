// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
)

// Temporal exports the spans it still holds in the full stop, which also closes its
// port. The short stop leaves the port open until the process ends.
func TestStopTemporal(t *testing.T) {
	// Nobody takes the spans here, and the exporter would try for seconds.
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "100") // Milliseconds.

	for exporter, full := range map[string]bool{"": false, "none": false, "otlp": true} {
		t.Run("exporter="+exporter, func(t *testing.T) {
			setExporter(t, exporter)

			run, err := temporalserver.Open(t.Context(), "", "", "test")
			if err != nil {
				t.Fatal(err)
			}

			run.Stop()

			var dialer net.Dialer

			conn, err := dialer.DialContext(t.Context(), "tcp", run.Address())
			if err == nil {
				_ = conn.Close()
			}

			if closed := err != nil; closed != full {
				t.Fatalf("Temporal's port closed: %t, want %t (%v)", closed, full, err)
			}
		})
	}
}

// setExporter unsets the variable for an empty exporter, because Temporal refuses an
// empty variable.
func setExporter(t *testing.T, exporter string) {
	t.Helper()
	t.Setenv("OTEL_TRACES_EXPORTER", exporter)

	if exporter != "" {
		return
	}

	err := os.Unsetenv("OTEL_TRACES_EXPORTER")
	if err != nil {
		t.Fatal(err)
	}
}

// With an address, Open dials that Temporal and reports on it. Stopping ends only the
// client, so the service stays up for its other users.
//
//nolint:paralleltest // Start sets the process's worker name, which TestStartNamesBuild reads.
func TestTemporalExternal(t *testing.T) {
	service := temporalserver.Start("test")

	defer service.Stop()

	address, namespace := service.GetFrontendHostPort(), service.GetDefaultNamespace()

	run, err := temporalserver.Open(t.Context(), address, namespace, "ignored")
	if err != nil {
		t.Fatal(err)
	}

	if run.Address() != address || run.Namespace() != namespace {
		t.Errorf("Open gives %q in %q, want %q in %q",
			run.Address(), run.Namespace(), address, namespace)
	}

	if !run.Healthy(t.Context()) {
		t.Error("the external Temporal isn't healthy")
	}

	run.Stop()

	_, err = service.GetDefaultClient().CheckHealth(t.Context(), nil)
	if err != nil {
		t.Errorf("Stop ended the service, not just its client: %v", err)
	}

	if run.Healthy(t.Context()) {
		t.Error("Healthy answers after Stop")
	}
}
