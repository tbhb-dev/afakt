// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

// Stop closes the embedded Temporal, with and without a trace exporter. A stop that
// arrives during the start doesn't fail it, so that the caller can stop as usual.
func TestStopTemporal(t *testing.T) {
	// Nobody takes the spans here, and the exporter would try for seconds.
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "100") // Milliseconds.

	for _, exporter := range []string{"", "none", "otlp"} {
		t.Run("exporter="+exporter, func(t *testing.T) {
			t.Setenv("OTEL_TRACES_EXPORTER", exporter)

			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			run, err := temporalserver.Open(ctx, "", "", "test", "", slog.Default())
			if err != nil {
				t.Fatal(err)
			}

			began := time.Now()

			err = run.Stop()
			if err != nil {
				t.Error(err)
			}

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

	// A workflow that the client starts is in the namespace that Open got.
	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "through-client", "nobody"

	_, err = run.Client.ExecuteWorkflow(t.Context(), opts, "job")
	if err == nil {
		_, err = service.Client.DescribeWorkflowExecution(t.Context(), opts.ID, "")
	}

	if err != nil {
		t.Errorf("a workflow of the client: %v", err)
	}

	err = run.Stop()
	if err != nil {
		t.Error(err)
	}

	_, err = service.Client.CheckHealth(t.Context(), nil)
	if err != nil {
		t.Errorf("Stop ended the service, not just its client: %v", err)
	}

	if run.Healthy(t.Context()) {
		t.Error("Healthy answers after Stop")
	}
}
