// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
)

// Stop closes the embedded Temporal, with and without a trace exporter.
func TestStopTemporal(t *testing.T) {
	// Nobody takes the spans here, and the exporter would try for seconds.
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "100") // Milliseconds.

	for _, exporter := range []string{"", "none", "otlp"} {
		t.Run("exporter="+exporter, func(t *testing.T) {
			t.Setenv("OTEL_TRACES_EXPORTER", exporter)

			run, err := temporalserver.Open(t.Context(), "", "", "test", "", slog.Default())
			if err != nil {
				t.Fatal(err)
			}

			began := time.Now()

			run.Stop()

			// A few seconds at most, with room for a busy computer.
			if took := time.Since(began); took > 10*time.Second {
				t.Errorf("the stop took %v", took)
			}

			var dialer net.Dialer

			conn, err := dialer.DialContext(t.Context(), "tcp", run.Address())
			if err == nil {
				_ = conn.Close()

				t.Fatal("Temporal's port is still open")
			}
		})
	}
}

// A stop that arrives during the start doesn't fail it, so the caller stops as usual.
//
//nolint:paralleltest // Start sets the process's worker name, which TestStartNamesBuild reads.
func TestStartDuringStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	run, err := temporalserver.Open(ctx, "", "", "test", t.TempDir(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	run.Stop()
}

// With an address, Open dials that Temporal and reports on it. Stopping ends only the
// client, so the service stays up for its other users.
//
//nolint:paralleltest // Start sets the process's worker name, which TestStartNamesBuild reads.
func TestTemporalExternal(t *testing.T) {
	service := temporalserver.StartInMemory(t, "test")

	address, namespace := service.GetFrontendHostPort(), service.GetDefaultNamespace()

	run, err := temporalserver.Open(
		t.Context(), address, namespace, "ignored", "", slog.Default(),
	)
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
