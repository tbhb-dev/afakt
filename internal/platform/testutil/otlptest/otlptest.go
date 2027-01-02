// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package otlptest stands in for a collector of OpenTelemetry on loopback, and for the ones that don't work.
package otlptest

import (
	"context"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	logs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	traces "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
)

const (
	room = 100
	wait = time.Minute
)

// Collector takes log records, metrics and spans over gRPC, and keeps the first requests.
type Collector struct {
	URL     string
	Logs    chan *logs.ExportLogsServiceRequest
	Metrics chan *metrics.ExportMetricsServiceRequest
	Traces  chan *traces.ExportTraceServiceRequest
}

type logService struct {
	logs.UnimplementedLogsServiceServer

	got chan *logs.ExportLogsServiceRequest
}

func (s logService) Export(
	_ context.Context, sent *logs.ExportLogsServiceRequest,
) (*logs.ExportLogsServiceResponse, error) {
	keep(s.got, sent)

	return new(logs.ExportLogsServiceResponse), nil
}

type metricService struct {
	metrics.UnimplementedMetricsServiceServer

	got chan *metrics.ExportMetricsServiceRequest
}

func (s metricService) Export(
	_ context.Context, sent *metrics.ExportMetricsServiceRequest,
) (*metrics.ExportMetricsServiceResponse, error) {
	keep(s.got, sent)

	return new(metrics.ExportMetricsServiceResponse), nil
}

type traceService struct {
	traces.UnimplementedTraceServiceServer

	got chan *traces.ExportTraceServiceRequest
}

func (s traceService) Export(
	_ context.Context, sent *traces.ExportTraceServiceRequest,
) (*traces.ExportTraceServiceResponse, error) {
	keep(s.got, sent)

	return new(traces.ExportTraceServiceResponse), nil
}

func keep[T any](into chan T, sent T) {
	select {
	case into <- sent:
	default:
	}
}

// Start runs a collector until the test ends.
func Start(t *testing.T) Collector {
	t.Helper()

	got := Collector{
		URL: "", Logs: make(chan *logs.ExportLogsServiceRequest, room),
		Metrics: make(chan *metrics.ExportMetricsServiceRequest, room),
		Traces:  make(chan *traces.ExportTraceServiceRequest, room),
	}
	listener := listen(t)
	server := grpc.NewServer()

	var logged logService

	var measured metricService

	var spanned traceService

	logged.got, measured.got, spanned.got = got.Logs, got.Metrics, got.Traces

	logs.RegisterLogsServiceServer(server, logged)
	metrics.RegisterMetricsServiceServer(server, measured)
	traces.RegisterTraceServiceServer(server, spanned)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	got.URL = "http://" + listener.Addr().String()

	return got
}

// Broken returns the URLs of collectors that don't work: one that's absent, one that never answers, and a port that
// speaks only HTTP.
func Broken(t *testing.T) map[string]string {
	t.Helper()

	absent, stalled := listen(t), listen(t)
	_ = absent.Close()

	web := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(web.Close)

	return map[string]string{
		"absent":    "http://" + absent.Addr().String(),
		"stalled":   "http://" + stalled.Addr().String(),
		"HTTP only": web.URL,
	}
}

// remote is an HTTP client.
type remote interface {
	Do(request *http.Request) (*http.Response, error)
}

// TraceID gets url, and returns the trace ID of the server's answer.
func TraceID(t *testing.T, client remote, url string) string {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil || request == nil {
		t.Fatal(err)

		return ""
	}

	response, err := client.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return ""
	}

	_ = response.Body.Close()

	return response.Header.Get("Afakt-Trace-Id")
}

// LogRecord waits for the first log record with body, and returns the attributes of its resource and its own.
func (c Collector) LogRecord(t *testing.T, body string) (map[string]string, map[string]string) {
	t.Helper()

	deadline := time.After(wait)

	for {
		select {
		case sent := <-c.Logs:
			resource, record, found := find(sent, body)
			if found {
				return resource, record
			}
		case <-deadline:
			t.Fatalf("no log record %q reached the collector", body)
		}
	}
}

// Span waits for the first span of the trace with this ID in hexadecimal, and returns its
// name.
func (c Collector) Span(t *testing.T, traceID string) string {
	t.Helper()

	deadline := time.After(wait)

	for {
		select {
		case sent := <-c.Traces:
			if name := spanName(sent, traceID); name != "" {
				return name
			}
		case <-deadline:
			t.Fatalf("no span of the trace %s reached the collector", traceID)
		}
	}
}

func spanName(sent *traces.ExportTraceServiceRequest, traceID string) string {
	for _, source := range sent.GetResourceSpans() {
		for _, scope := range source.GetScopeSpans() {
			for _, span := range scope.GetSpans() {
				if hex.EncodeToString(span.GetTraceId()) == traceID {
					return span.GetName()
				}
			}
		}
	}

	return ""
}

// Metric waits for the first metric with this name.
func (c Collector) Metric(t *testing.T, name string) {
	t.Helper()

	deadline := time.After(wait)

	for {
		select {
		case sent := <-c.Metrics:
			if strings.Contains(sent.String(), strconv.Quote(name)) {
				return
			}
		case <-deadline:
			t.Fatalf("no metric %q reached the collector", name)
		}
	}
}

func find(
	sent *logs.ExportLogsServiceRequest,
	body string,
) (map[string]string, map[string]string, bool) {
	for _, source := range sent.GetResourceLogs() {
		for _, scope := range source.GetScopeLogs() {
			for _, line := range scope.GetLogRecords() {
				if line.GetBody().GetStringValue() == body {
					return Texts(
							source.GetResource().GetAttributes(),
						), Texts(
							line.GetAttributes(),
						), true
				}
			}
		}
	}

	return nil, nil, false
}

// Texts returns the attributes that are texts.
func Texts(attributes []*common.KeyValue) map[string]string {
	got := map[string]string{}
	for _, attribute := range attributes {
		got[attribute.GetKey()] = attribute.GetValue().GetStringValue()
	}

	return got
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}
