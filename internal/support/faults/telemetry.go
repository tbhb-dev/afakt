// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	nometric "go.opentelemetry.io/otel/metric/noop"
	notrace "go.opentelemetry.io/otel/trace/noop"
)

const scope = "go.tbhb.dev/afakt/internal/support/faults"

// outcome is how a call ended. It's a label of a metric, so it has only these values.
type outcome string

const (
	worked    outcome = "ok"        // The first try worked.
	recovered outcome = "recovered" // A later try worked.
	failed    outcome = "failed"
	canceled  outcome = "canceled" // The caller didn't want the result anymore.
)

// unnamed is the error.type of an error that names no fault. The error's text can come from outside, so it stays out.
const unnamed = "failure"

// Telemetry records one span and one duration for each Call or Retry, whatever its number of tries.
type Telemetry struct {
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

// NewTelemetry returns a Telemetry that records to tracers and meters. A nil one of them records nothing.
func NewTelemetry(tracers trace.TracerProvider, meters metric.MeterProvider) (*Telemetry, error) {
	if tracers == nil {
		tracers = notrace.NewTracerProvider()
	}

	if meters == nil {
		meters = nometric.NewMeterProvider()
	}

	duration, err := meters.Meter(scope).Float64Histogram("afakt.call.duration",
		metric.WithUnit("s"),
		metric.WithDescription("How long a call that leaves the process takes, with all its tries and waits."),
		// OpenTelemetry's own limits are for milliseconds. Calls take from a few of those to 6 hours.
		//nolint:mnd // The limits of the buckets.
		metric.WithExplicitBucketBoundaries(.01, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300, 900, 3600, 21600),
	)
	if err != nil {
		return nil, fmt.Errorf("make the histogram of durations: %w", err)
	}

	return &Telemetry{tracer: tracers.Tracer(scope), duration: duration}, nil
}

// start begins the span of a call. The caller has to call the returned function with the result, which ends it.
//
//nolint:spancheck // The returned function ends the span.
func (t *Telemetry) start(
	ctx context.Context,
	opts Options,
) (context.Context, func(tries int, err error)) {
	if t == nil {
		return ctx, func(int, error) {}
	}

	began := time.Now()
	operation := attribute.String("afakt.call.operation", opts.Operation)
	ctx, span := t.tracer.Start(ctx, opts.Operation, trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(operation, attribute.String("afakt.call.subject", opts.Subject)))

	return ctx, func(tries int, err error) {
		result := outcomeOf(ctx, tries, err)
		labels := []attribute.KeyValue{
			operation,
			attribute.String("afakt.call.outcome", string(result)),
		}

		if result == failed {
			kind := unnamed
			if fault, named := Of(err); named {
				kind = fault.String()
			}

			labels = append(labels, attribute.String("error.type", kind))
			span.SetStatus(codes.Error, kind)
		}

		t.duration.Record(ctx, time.Since(began).Seconds(), metric.WithAttributes(labels...))
		span.SetAttributes(labels...)
		span.SetAttributes(attribute.Int("afakt.call.tries", tries))
		span.End()
	}
}

// outcomeOf says how a call with the caller's ctx ended. If something other than the caller canceled, it failed.
func outcomeOf(ctx context.Context, tries int, err error) outcome {
	switch {
	case err == nil && tries > 1:
		return recovered
	case err == nil:
		return worked
	case errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled):
		return canceled
	default:
		return failed
	}
}
