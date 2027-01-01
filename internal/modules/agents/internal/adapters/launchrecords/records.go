// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package launchrecords says in telemetry when each agent launch is accepted and when it
// ends.
package launchrecords

import (
	"cmp"
	"context"
	"log/slog"
	"net/url"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	notrace "go.opentelemetry.io/otel/trace/noop"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const scope = "go.tbhb.dev/afakt/internal/modules/agents"

// Records records each launch with a short span and a log line when it's accepted and
// when it ends. No span stays open in between.
type Records struct {
	tracer trace.Tracer
	log    *slog.Logger
}

// New records to providers and log. Without providers, it only writes the log lines.
func New(providers *telemetry.Providers, log *slog.Logger) *Records {
	tracer := notrace.NewTracerProvider().Tracer(scope)
	if providers != nil {
		tracer = providers.Tracers.Tracer(scope)
	}

	return &Records{tracer: tracer, log: log}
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

	r.say(ctx, "agent launch accepted", attributes(record))

	return nil
}

// End records the result of a launch, in the trace of its acceptance. Call it once for
// each launch. A refused workload has its code in refusal, which is empty otherwise.
//
// A launch that didn't succeed and wasn't cancelled failed. Its error.type is refusal or
// its outcome, each from a fixed list, and never its reason or message.
func (r *Records) End(ctx context.Context, record agents.LaunchRecord, refusal string) {
	ctx = telemetry.Resume(context.WithoutCancel(ctx), record.TraceParent)
	all, failure := attributes(record), ""

	outcome := record.Result.Outcome
	if outcome != agents.Succeeded && outcome != agents.Cancelled {
		failure = cmp.Or(refusal, string(outcome))
		all = append(all, attribute.String("error.type", failure))
	}

	ctx, span := r.tracer.Start(ctx, "agent_launch.end", trace.WithAttributes(all...))
	defer span.End()

	if failure != "" {
		span.SetStatus(codes.Error, failure)
	}

	r.say(ctx, "agent launch ended", all)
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
		{"afakt.agent_launch.harness", record.Launch.Harness},
		{"gen_ai.request.model", record.Launch.Model},
		{"afakt.agent_launch.effort", record.Launch.Effort},
		{"afakt.repository.host", address.Hostname()},
		{"afakt.workload.id", record.Result.WorkloadID},
		{"afakt.worker.id", record.Result.Worker},
		{"afakt.agent_launch.outcome", string(record.Result.Outcome)},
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
func (r *Records) say(ctx context.Context, message string, all []attribute.KeyValue) {
	var line []slog.Attr

	for _, field := range all {
		line = append(line, slog.Any(string(field.Key), field.Value.AsInterface()))
	}

	if span := trace.SpanContextFromContext(ctx); span.HasTraceID() {
		line = append(line, slog.String("trace_id", span.TraceID().String()))
	}

	r.log.LogAttrs(ctx, slog.LevelInfo, message, line...)
}
