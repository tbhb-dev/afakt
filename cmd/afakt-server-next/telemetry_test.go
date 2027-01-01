// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"io"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
)

func TestServerSendsLogs(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	collector := otlptest.Start(t)
	ctx, cancel := context.WithCancel(t.Context())
	reader, done := launchTestServer(ctx, shortfoldertest.Data(t), defaultModules(),
		envLookup(map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collector.URL}))

	go func() { _, _ = io.Copy(testingStderr{t}, reader) }()

	resource, record := collector.LogRecord(t, "the server's worker runs")
	if resource["service.name"] != programName || resource["deployment.environment.name"] == "" ||
		record["namespace"] == "" {
		t.Errorf("the log record has %q, and its resource %q", record, resource)
	}

	cancel()

	if status := <-done; status != 0 {
		t.Errorf("status = %d", status)
	}
}

type testingStderr struct{ t *testing.T }

func (w testingStderr) Write(p []byte) (int, error) { println(string(p)); return len(p), nil }
