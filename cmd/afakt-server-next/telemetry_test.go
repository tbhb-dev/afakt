// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
)

// The collector gets the server's log records, and one request's completion record and span
// under one trace ID, with the durations.
func TestServerSendsTelemetry(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	collector := otlptest.Start(t)
	ctx, cancel := context.WithCancel(t.Context())

	defer cancel()

	dir := shortfoldertest.Data(t)
	reader, done := launchTestServer(ctx, dir, defaultModules(),
		envLookup(map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collector.URL}))

	awaitHealthAddress(t, reader)

	resource, record := collector.LogRecord(t, "the server's worker runs")
	if resource["service.name"] != programName || resource["deployment.environment.name"] == "" ||
		record["namespace"] == "" {
		t.Errorf("the log record has %q, and its resource %q", record, resource)
	}

	traceID := otlptest.TraceID(t, unixClient(filepath.Join(dir, apiSocketFile)),
		"http://afakt/api/v1/system/status")

	_, ended := collector.LogRecord(t, "request ended")
	if ended["trace_id"] != traceID || ended["http.route"] != "/api/v1/system/status" {
		t.Errorf("the completion record of %s has %q", traceID, ended)
	}

	cancel()

	if status := <-done; status != 0 {
		t.Errorf("status = %d", status)
	}

	// The stop sends what's left.
	if name := collector.Span(t, traceID); name != "GET /api/v1/system/status" {
		t.Errorf("the span is %q", name)
	}

	collector.Metric(t, "http.server.request.duration")
}
