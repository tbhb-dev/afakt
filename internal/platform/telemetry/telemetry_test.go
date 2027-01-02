// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/telemetry"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
)

const (
	endpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"
	message  = "a line"
	service  = "afakt-test"
	version  = "v1.2.3"
)

// start starts telemetry as a program with address in its environment does.
func start(
	t *testing.T,
	address string,
	stderr io.Writer,
) (*slog.Logger, *telemetry.Providers, error) {
	t.Helper()

	return telemetry.Start(t.Context(), telemetry.Program{
		Service: service,
		Version: "v1.2.3",
		Stderr:  stderr,
		Level:   slog.LevelInfo,
		Format:  "json",
		Lookup:  func(name string) (string, bool) { return address, address != "" && name == endpoint },
	})
}

// Without the variable there's only standard error. A broken URL stops the start, without repeating it.
func TestStartWithoutCollector(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer

	log, providers, err := start(t, "", &stderr)
	log.InfoContext(t.Context(), message)
	providers.Stop(t.Context(), time.Second)

	if err != nil || providers != nil || !strings.Contains(stderr.String(), message) {
		t.Errorf("providers %v, error %v, and stderr %q", providers, err, stderr.String())
	}

	_, _, err = start(t, "made-up-collector:4317", io.Discard)
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("start with a broken URL: %v", err)
	}
}

// The collector gets the records of the logger's level, with their names, and metrics while the program runs. The
// environment that the person set wins over the default.
func TestSend(t *testing.T) {
	t.Setenv("OTEL_METRIC_EXPORT_INTERVAL", "10")
	send(t, "production")

	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=staging")
	send(t, "staging")
}

// send records a line and a count, and checks what the collector gets, as one of the environment.
func send(t *testing.T, environment string) {
	t.Helper()

	collector := otlptest.Start(t)

	log, providers, err := start(t, collector.URL, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if providers == nil {
		panic("no providers") // Nilaway doesn't take t.Fatal to end here.
	}

	defer providers.Stop(t.Context(), time.Second)

	count, err := providers.Meters.Meter("test").Int64Counter("afakt.test")
	if err != nil {
		panic(err)
	}

	count.Add(t.Context(), 1)
	log.DebugContext(t.Context(), message)
	log.With("workload", "w1").InfoContext(t.Context(), message, "error", context.Canceled)

	resource, record := collector.LogRecord(t, message)
	sent := <-collector.Metrics // Before the program stops.

	if record["workload"] != "w1" || record["error"] != context.Canceled.Error() {
		t.Errorf("the record has %q", record)
	}

	names := []string{
		resource["service.name"],
		resource["service.version"],
		resource["deployment.environment.name"],
	}
	if !slices.Equal(names, []string{service, version, environment}) {
		t.Errorf("the log's resource is %q", resource)
	}

	source := otlptest.Texts(sent.GetResourceMetrics()[0].GetResource().GetAttributes())
	if source["service.name"] != service || source["service.version"] != version {
		t.Errorf("the metrics' resource is %q", source)
	}
}

// A program that records no metric sends none.
func TestNoEmptyMetrics(t *testing.T) {
	t.Setenv("OTEL_METRIC_EXPORT_INTERVAL", "10")

	collector := otlptest.Start(t)

	_, providers, err := start(t, collector.URL, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(100 * time.Millisecond)
	providers.Stop(t.Context(), time.Second)

	if len(collector.Metrics) != 0 || len(collector.Logs) != 0 {
		t.Errorf(
			"got %d requests with metrics and %d with logs",
			len(collector.Metrics),
			len(collector.Logs),
		)
	}
}

// A collector that doesn't work gets one warning, without its address or the token for it, and holds up the end for no
// longer than the limit.
func TestBrokenCollector(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "authorization=made-up-token,made-up-token")

	const limit = time.Second

	for name, address := range otlptest.Broken(t) {
		var stderr bytes.Buffer

		log, providers, err := start(
			t,
			strings.Replace(address, "//", "//person:made-up-password@", 1),
			&stderr,
		)
		if err != nil {
			t.Fatal(err)
		}

		log.InfoContext(t.Context(), message)

		began := time.Now()

		providers.Stop(t.Context(), limit)

		took, got := time.Since(began), stderr.String()
		host := strings.TrimPrefix(address, "http://")

		if took >= 2*limit || strings.Count(got, "\n") != 2 ||
			strings.Count(got, `"level":"WARN"`) != 1 ||
			!strings.Contains(got, "OTEL_EXPORTER_OTLP_ENDPOINT has the URL of its gRPC port") ||
			!strings.Contains(got, `"error.type":"`) ||
			strings.Contains(got, host) ||
			strings.Contains(got, "made-up") {
			t.Errorf("%s: stopped after %s, with %s", name, took, got)
		}
	}
}
