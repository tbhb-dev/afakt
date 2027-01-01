// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry_test

import (
	"bytes"
	"io"
	"log/slog"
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

// The collector gets metrics while the program runs.
func TestSend(t *testing.T) {
	t.Setenv("OTEL_METRIC_EXPORT_INTERVAL", "10")

	collector := otlptest.Start(t)

	_, providers, err := start(t, collector.URL, io.Discard)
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

	sent := <-collector.Metrics // Before the program stops.

	source := otlptest.Texts(sent.GetResourceMetrics()[0].GetResource().GetAttributes())
	if source["service.name"] != service || source["service.version"] != version {
		t.Errorf("the metrics' resource is %q", source)
	}
}

// endSpan records a span, so that there's something to send.
func endSpan(t *testing.T, providers *telemetry.Providers) {
	t.Helper()

	if providers != nil { // Without them, the test misses its warning.
		_, span := providers.Tracers.Tracer("test").Start(t.Context(), "work")
		span.End()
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

		endSpan(t, providers)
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
