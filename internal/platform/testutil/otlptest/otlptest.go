// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package otlptest stands in for a collector of OpenTelemetry on loopback, and for the ones that don't work.
package otlptest

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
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

// Collector takes log records, spans, and metrics over gRPC, and keeps the first requests.
type Collector struct {
	URL     string
	Logs    chan *logs.ExportLogsServiceRequest
	Metrics chan *metrics.ExportMetricsServiceRequest
	Traces  chan *traces.ExportTraceServiceRequest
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

	logged.got, measured.got = got.Logs, got.Metrics

	logs.RegisterLogsServiceServer(server, logged)
	metrics.RegisterMetricsServiceServer(server, measured)

	traces.RegisterTraceServiceServer(server,
		traceService{traces.UnimplementedTraceServiceServer{}, got.Traces})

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
