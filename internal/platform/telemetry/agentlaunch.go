// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	nometric "go.opentelemetry.io/otel/metric/noop"
	notrace "go.opentelemetry.io/otel/trace/noop"
)

const (
	scope       = "go.tbhb.dev/afakt/internal/platform/telemetry"
	traceParent = "traceparent"
	harnessKey  = "afakt.agent_launch.harness"
	outcomeKey  = "afakt.agent_launch.outcome"
)

// AgentLaunch is what a span and a log line may say of an agent launch. It has no place for a prompt, an
// output, a reason, or the text of an error. An empty field isn't recorded.
type AgentLaunch struct {
	ID, Harness, Model, Effort string
	// Repository is its host and path, without a scheme.
	Repository string
	// A launch gets these later. Harness and Outcome label metrics, so each is from a fixed set.
	WorkloadID, Worker, Outcome string
	ExitCode                    *int
}

func (l AgentLaunch) attributes() []attribute.KeyValue {
	var all []attribute.KeyValue

	for _, field := range []struct{ key, value string }{
		{"afakt.agent_launch.id", l.ID},
		{harnessKey, l.Harness},
		{"gen_ai.request.model", l.Model},
		{"afakt.agent_launch.effort", l.Effort},
		{"afakt.repository", l.Repository},
		{"afakt.workload.id", l.WorkloadID},
		{"afakt.worker.id", l.Worker},
		{outcomeKey, l.Outcome},
	} {
		if field.value != "" {
			all = append(all, attribute.String(field.key, field.value))
		}
	}

	if l.ExitCode != nil {
		all = append(all, attribute.Int("process.exit.code", *l.ExitCode))
	}

	return all
}

// AgentLaunches records each agent launch when it's accepted and when it ends, with a short span and a log
// line, and how long it waited and ran. No span stays open in between.
type AgentLaunches struct {
	tracer           trace.Tracer
	log              *slog.Logger
	waiting, running metric.Float64Histogram
}

// NewAgentLaunches records to providers and log. Without providers, it only writes the log lines.
func NewAgentLaunches(providers *Providers, log *slog.Logger) (*AgentLaunches, error) {
	var (
		tracers trace.TracerProvider = notrace.NewTracerProvider()
		meters  metric.MeterProvider = nometric.NewMeterProvider()
	)

	if providers != nil {
		tracers, meters = providers.Tracers, providers.Meters
	}

	// In seconds, from seconds to hours.
	limits := []float64{1, 5, 10, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400}
	histogram := func(name, description string) (metric.Float64Histogram, error) {
		return meters.Meter(scope).Float64Histogram(name,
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

	return &AgentLaunches{
		tracer: tracers.Tracer(scope), log: log, waiting: waiting, running: running,
	}, nil
}

// Accept records the acceptance of a launch, in the trace of ctx if there's one. It calls keep to save the
// launch with the W3C traceparent of its span, which is empty without a collector, for [AgentLaunches.End].
// A launch that keep fails to save isn't accepted, and gets no log line.
func (a *AgentLaunches) Accept(
	ctx context.Context, launch AgentLaunch, keep func(context.Context, string) error,
) error {
	ctx, span := a.tracer.Start(ctx, "agent_launch.accept",
		trace.WithAttributes(launch.attributes()...))
	defer span.End()

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)

	err := keep(ctx, carrier.Get(traceParent))
	if err != nil {
		span.SetStatus(codes.Error, "not_saved")
		span.SetAttributes(attribute.String("error.type", "not_saved"))

		return err
	}

	a.say(ctx, "agent launch accepted", launch)

	return nil
}

// End records the result of a launch, in the trace of saved, the traceparent of its acceptance. A worker
// took its workload at claimed, which is zero if none did. With a zero accepted, because nobody knows
// whether a worker took it, no duration is recorded. Call it once for each launch.
func (a *AgentLaunches) End(
	ctx context.Context, saved string, launch AgentLaunch, accepted, claimed time.Time,
) {
	// Only the saved span can be the parent, and not one that the caller happens to have.
	ctx = propagation.TraceContext{}.Extract(
		trace.ContextWithSpanContext(context.WithoutCancel(ctx), trace.SpanContext{}),
		propagation.MapCarrier{traceParent: saved},
	)

	ctx, span := a.tracer.Start(ctx, "agent_launch.end",
		trace.WithAttributes(launch.attributes()...))
	defer span.End()

	a.say(ctx, "agent launch ended", launch)

	if accepted.IsZero() {
		return
	}

	labels := metric.WithAttributes(
		attribute.String(harnessKey, launch.Harness), attribute.String(outcomeKey, launch.Outcome),
	)

	waited := time.Since(accepted)
	if !claimed.IsZero() {
		waited = claimed.Sub(accepted)
		a.running.Record(ctx, max(time.Since(claimed), 0).Seconds(), labels)
	}

	a.waiting.Record(ctx, max(waited, 0).Seconds(), labels)
}

// say writes one line about a launch, with the same names as on the span.
func (a *AgentLaunches) say(ctx context.Context, message string, launch AgentLaunch) {
	var line []slog.Attr

	for _, field := range launch.attributes() {
		line = append(line, slog.Any(string(field.Key), field.Value.AsInterface()))
	}

	if span := trace.SpanContextFromContext(ctx); span.HasTraceID() {
		line = append(line, slog.String("trace_id", span.TraceID().String()))
	}

	a.log.LogAttrs(ctx, slog.LevelInfo, message, line...)
}
