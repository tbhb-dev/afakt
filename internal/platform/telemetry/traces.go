// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const traceParent = "traceparent"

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
