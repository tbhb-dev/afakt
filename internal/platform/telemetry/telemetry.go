// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package telemetry sends spans and metrics to the collector that a person has chosen.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"

	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const endpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"

// Providers send what they record to one collector. Spans go out in the background, and metrics only at Stop.
type Providers struct {
	Tracers *trace.TracerProvider
	Meters  *metric.MeterProvider

	// The SDK's periodic reader would also export when there's nothing to send, and so connect.
	reader  *metric.ManualReader
	metrics *otlpmetricgrpc.Exporter
}

// New returns providers for the collector that lookup finds in OTEL_EXPORTER_OTLP_ENDPOINT, the URL of its gRPC port.
// Without one, it returns nil and starts nothing. It connects only once there's something to send.
//
// Nobody hears of a collector that fails: New also silences the log and the errors of OpenTelemetry in this process.
func New(
	ctx context.Context, service, version string, lookup func(string) (string, bool),
) (*Providers, error) {
	address, _ := lookup(endpoint)
	if address == "" {
		return nil, nil //nolint:nilnil // Most people have no collector, and that's no error.
	}

	// The exporter would send to a default address instead of a broken one.
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%s has no http or https URL: %w", endpoint, os.ErrInvalid)
	}

	// Both would write to standard error.
	otel.SetLogger(logr.Discard())
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {}))

	var never otlptracegrpc.RetryConfig

	spans, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpointURL(address), otlptracegrpc.WithRetry(never))
	metrics, metricsErr := otlpmetricgrpc.New(ctx,
		otlpmetricgrpc.WithEndpointURL(address),
		otlpmetricgrpc.WithRetry(otlpmetricgrpc.RetryConfig(never)))

	err = errors.Join(err, metricsErr)
	if err != nil {
		return nil, fmt.Errorf("make the exporters: %w", err)
	}

	source := resource.NewSchemaless(semconv.ServiceName(service), semconv.ServiceVersion(version))
	reader := metric.NewManualReader(
		metric.WithTemporalitySelector(metrics.Temporality),
		metric.WithAggregationSelector(metrics.Aggregation),
	)

	return &Providers{
		Tracers: trace.NewTracerProvider(trace.WithBatcher(spans), trace.WithResource(source)),
		Meters:  metric.NewMeterProvider(metric.WithReader(reader), metric.WithResource(source)),
		reader:  reader,
		metrics: metrics,
	}, nil
}

// Stop sends the rest and ends the providers. It returns after limit at the latest, and what's left then is lost.
func (p *Providers) Stop(limit time.Duration) {
	p.StopContext(context.Background(), limit)
}

// StopContext is like Stop, using ctx as the parent of the flush deadline.
func (p *Providers) StopContext(ctx context.Context, limit time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	// Both at once, so that a slow answer to one doesn't use up the time of the other.
	var both sync.WaitGroup

	both.Go(func() { _ = p.Tracers.Shutdown(ctx) })
	both.Go(func() { p.stopMeters(ctx) })
	both.Wait()
}

// stopMeters sends the metrics, if there are any, and ends their provider.
func (p *Providers) stopMeters(ctx context.Context) {
	var all metricdata.ResourceMetrics

	err := p.reader.Collect(ctx, &all)
	if err == nil && len(all.ScopeMetrics) > 0 {
		_ = p.metrics.Export(ctx, &all)
	}

	_ = p.Meters.Shutdown(ctx)
	_ = p.metrics.Shutdown(ctx)
}
