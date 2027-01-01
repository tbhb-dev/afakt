// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package launchrecords says in telemetry when each agent launch is accepted and when it
// ends, and how long it waited and ran.
package launchrecords

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	nometric "go.opentelemetry.io/otel/metric/noop"
	notrace "go.opentelemetry.io/otel/trace/noop"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	scope      = "go.tbhb.dev/afakt/internal/modules/agents"
	harnessKey = "afakt.agent_launch.harness"
	outcomeKey = "afakt.agent_launch.outcome"
)

// Records records each launch with a short span and a log line when it's accepted and
// when it ends. No span stays open in between.
type Records struct {
	tracer           trace.Tracer
	log              *slog.Logger
	waiting, running metric.Float64Histogram
}

// New records to providers and log. Without providers, it only writes the log lines.
func New(providers *telemetry.Providers, log *slog.Logger) (*Records, error) {
	var (
		tracer = notrace.NewTracerProvider().Tracer(scope)
		meter  = nometric.NewMeterProvider().Meter(scope)
	)

	if providers != nil {
		tracer, meter = providers.Tracers.Tracer(scope), providers.Meters.Meter(scope)
	}

	// In seconds, from seconds to hours.
	limits := []float64{1, 5, 10, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400}
	histogram := func(name, description string) (metric.Float64Histogram, error) {
		return meter.Float64Histogram(name,
			metric.WithUnit("s"), metric.WithDescription(description),
			metric.WithExplicitBucketBoundaries(limits...))
	}

	waiting, waitErr := histogram("afakt.agent_launch.wait.duration",
		"How long an agent launch waited for a worker to take its workload.")
	running, runErr := histogram("afakt.agent_launch.run.duration",
		"How long an agent launch took from there to its result.")

	err := errors.Join(waitErr, runErr)
	if err != nil {
		return nil, fmt.Errorf("make the histograms of durations: %w", err)
	}

	return &Records{tracer: tracer, log: log, waiting: waiting, running: running}, nil
}

// Accept records the acceptance of a launch, in the trace of ctx if there's one. It calls
// keep to save the launch with the traceparent of its span, which is empty without a
// collector. A launch that keep fails to save isn't accepted, and gets no log line.
func (r *Records) Accept(
	ctx context.Context, record agents.LaunchRecord, keep func(context.Context, string) error,
) error {
	ctx, span := r.tracer.Start(ctx, "agent_launch.accept",
		trace.WithAttributes(attributes(record)...))
	defer span.End()

	err := keep(ctx, telemetry.TraceParent(ctx))
	if err != nil {
		span.SetStatus(codes.Error, "not_saved")
		span.SetAttributes(attribute.String("error.type", "not_saved"))

		return err
	}

	r.say(ctx, "agent launch accepted", record)

	return nil
}

// End records the result of a launch, in the trace of its acceptance. A worker took its
// workload at claimed, which is zero if none did. With a zero CreatedAt, because nobody
// knows whether a worker took it, no duration counts. Call it once for each launch.
func (r *Records) End(ctx context.Context, record agents.LaunchRecord, claimed time.Time) {
	ctx = telemetry.Resume(context.WithoutCancel(ctx), record.TraceParent)

	ctx, span := r.tracer.Start(ctx, "agent_launch.end",
		trace.WithAttributes(attributes(record)...))
	defer span.End()

	r.say(ctx, "agent launch ended", record)

	if record.CreatedAt.IsZero() {
		return
	}

	labels := metric.WithAttributes(attribute.String(harnessKey, record.Launch.Harness),
		attribute.String(outcomeKey, string(record.Result.Outcome)))

	waited := time.Since(record.CreatedAt)
	if !claimed.IsZero() {
		waited = claimed.Sub(record.CreatedAt)
		r.running.Record(ctx, max(time.Since(claimed), 0).Seconds(), labels)
	}

	r.waiting.Record(ctx, max(waited, 0).Seconds(), labels)
}

// attributes are all that a span and a log line say of a launch. They never have its
// prompt, output, reason, or the text of an error, and of its repository only the host.
func attributes(record agents.LaunchRecord) []attribute.KeyValue {
	var address url.URL

	if from := record.Launch.Workspace; from != nil && from.Git != nil {
		// A checked address parses. Its error could repeat the address, so nothing keeps it.
		_ = address.UnmarshalBinary([]byte(from.Git.Repository))
	}

	var all []attribute.KeyValue

	for _, field := range []struct{ key, value string }{
		{"afakt.agent_launch.id", record.Launch.LaunchID},
		{harnessKey, record.Launch.Harness},
		{"gen_ai.request.model", record.Launch.Model},
		{"afakt.agent_launch.effort", record.Launch.Effort},
		{"afakt.repository.host", address.Hostname()},
		{"afakt.workload.id", record.Result.WorkloadID},
		{"afakt.worker.id", record.Result.Worker},
		{outcomeKey, string(record.Result.Outcome)},
	} {
		if field.value != "" {
			all = append(all, attribute.String(field.key, field.value))
		}
	}

	if record.Result.ExitCode != nil {
		all = append(all, attribute.Int("process.exit.code", *record.Result.ExitCode))
	}

	return all
}

// say writes one line about a launch, with the same names as on the span.
func (r *Records) say(ctx context.Context, message string, record agents.LaunchRecord) {
	var line []slog.Attr

	for _, field := range attributes(record) {
		line = append(line, slog.Any(string(field.Key), field.Value.AsInterface()))
	}

	if span := trace.SpanContextFromContext(ctx); span.HasTraceID() {
		line = append(line, slog.String("trace_id", span.TraceID().String()))
	}

	r.log.LogAttrs(ctx, slog.LevelInfo, message, line...)
}
