// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	nometric "go.opentelemetry.io/otel/metric/noop"
	notrace "go.opentelemetry.io/otel/trace/noop"
)

const traceParent = "traceparent"

// Scope is the tracer and the meter of one package.
type Scope struct {
	Tracer trace.Tracer
	Meter  metric.Meter
}

// Scope returns those of the package name. Without providers, they record nothing.
func (p *Providers) Scope(name string) Scope {
	if p == nil {
		return Scope{
			notrace.NewTracerProvider().Tracer(name), nometric.NewMeterProvider().Meter(name),
		}
	}

	return Scope{p.Tracers.Tracer(name), p.Meters.Meter(name)}
}

// TraceParent returns the W3C traceparent of the span of ctx, for [Resume]. It's empty without one.
func TraceParent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)

	return carrier.Get(traceParent)
}

// Resume returns ctx in the trace of a saved traceparent, and of no span that ctx already has.
func Resume(ctx context.Context, saved string) context.Context {
	ctx = trace.ContextWithSpanContext(ctx, trace.SpanContext{})

	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{traceParent: saved})
}
