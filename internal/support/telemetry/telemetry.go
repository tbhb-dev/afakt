// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package telemetry sends spans to the collector that a person has chosen.
package telemetry

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/go-logr/logr"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"

	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const endpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"

// Providers send what they record to one collector, in the background.
type Providers struct{ Tracers *trace.TracerProvider }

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

	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpointURL(address), otlptracegrpc.WithRetry(never))
	if err != nil {
		return nil, fmt.Errorf("make the exporter: %w", err)
	}

	source := resource.NewSchemaless(semconv.ServiceName(service), semconv.ServiceVersion(version))

	return &Providers{
		Tracers: trace.NewTracerProvider(trace.WithBatcher(exporter), trace.WithResource(source)),
	}, nil
}

// Stop sends the rest and ends the providers. It returns after limit at the latest, and what's left then is lost.
func (p *Providers) Stop(limit time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	_ = p.Tracers.Shutdown(ctx)
}
