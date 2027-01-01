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

	"google.golang.org/grpc"

	metrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	traces "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
)

const room = 100

// Collector takes spans and metrics over gRPC, and keeps the first requests.
type Collector struct {
	URL     string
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
		URL: "", Metrics: make(chan *metrics.ExportMetricsServiceRequest, room),
		Traces: make(chan *traces.ExportTraceServiceRequest, room),
	}
	listener := listen(t)
	server := grpc.NewServer()

	var measured metricService

	measured.got = got.Metrics

	metrics.RegisterMetricsServiceServer(server, measured)

	var traced traceService

	traced.got = got.Traces

	traces.RegisterTraceServiceServer(server, traced)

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
