// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What a server records of each request that it receives.

package telemetry

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const (
	// TraceHeader is the header of every answer, with the ID of the request's trace.
	TraceHeader = "Afakt-Trace-Id"
	// Panicked is the code of an answer that a panic cut.
	Panicked = "panic"

	// unmatched names the span and the route of a request that no route takes.
	unmatched = "unmatched"
	traceKey  = "trace_id"
	scope     = "go.tbhb.dev/afakt/internal/platform/telemetry"
)

// HTTP records the requests that a server receives: each in a span, a log line, and a
// measurement of how long it took.
type HTTP struct {
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

// NewHTTP returns the recorder that uses these providers. A nil one records nothing.
func NewHTTP(tracers trace.TracerProvider, meters metric.MeterProvider) *HTTP {
	if tracers == nil {
		tracers = noop.NewTracerProvider()
	}

	if meters == nil {
		meters = metricnoop.NewMeterProvider()
	}

	// The ones of the semantic conventions, because the SDK's own are for milliseconds.
	seconds := []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}
	// It fails only for a name or a unit that isn't allowed, and both are fixed.
	duration, _ := meters.Meter(scope).Float64Histogram("http.server.request.duration",
		metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(seconds...))

	return &HTTP{tracer: tracers.Tracer(scope), duration: duration}
}

// HTTP returns the recorder that sends to the collector of p, which is nil without one.
func (p *Providers) HTTP() *HTTP {
	if p == nil {
		return NewHTTP(nil, nil)
	}

	return NewHTTP(p.Tracers, p.Meters)
}

// Request is the record of one request, from HTTP.Start until End.
type Request struct {
	http          *HTTP
	span          trace.Span
	own           bool // The span isn't the caller's, so its ID names this request.
	ended         bool // The span has ended.
	method, route string
	began         time.Time
}

// Start starts the record of a request that the route with pattern takes, or of one that
// no route takes if pattern is empty. A valid traceparent in header makes the caller's
// span the parent. The returned context has the trace, also when nothing records it.
func (h *HTTP) Start(
	ctx context.Context, method, pattern string, header http.Header,
) (context.Context, *Request) {
	name, route := pattern, pattern
	if pattern == "" {
		name, route = unmatched, unmatched
	} else if _, path, found := strings.Cut(pattern, " "); found {
		route = strings.TrimLeft(path, " \t")
	}

	parent := trace.SpanContextFromContext(
		propagation.TraceContext{}.Extract(ctx, propagation.HeaderCarrier(header)),
	)
	if parent.IsValid() {
		// The caller's choice not to sample doesn't switch off the server's record. The
		// tracestate is a header of the request, so it stays out.
		ctx = trace.ContextWithRemoteSpanContext(ctx, parent.
			WithTraceFlags(parent.TraceFlags().WithSampled(true)).
			WithTraceState(trace.TraceState{}))
	}

	method, began := bounded(method), time.Now()
	ctx, span := h.tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(semconv.HTTPRequestMethodKey.String(method), semconv.HTTPRoute(route)))
	made := span.SpanContext()
	record := &Request{
		http: h, span: span, own: made.IsValid() && made.SpanID() != parent.SpanID(),
		ended: false, method: method, route: route, began: began,
	}

	if !made.HasTraceID() { // No provider, and no caller with a trace.
		var config trace.SpanContextConfig

		config.TraceID = newTraceID()
		ctx = trace.ContextWithSpanContext(ctx, trace.NewSpanContext(config))
	}

	return ctx, record
}

// Answered ends the span as the answer starts, for a route that streams and would keep it
// open. The code is the one of the answer's problem, or empty.
func (r *Request) Answered(status int, code string) {
	if r.ended {
		return
	}

	r.ended = true
	r.span.SetAttributes(r.attributes(status, code)...)

	if failed := errorType(status, code); failed != "" {
		r.span.SetStatus(codes.Error, failed)
	}

	r.span.End()
}

// End ends the record of a request with the status of its answer and the code of its
// problem, or an empty one. It writes the log line while the span is active, unless
// Answered has ended it.
func (r *Request) End(
	ctx context.Context, log *slog.Logger, level slog.Level, status int, code string,
) {
	took := time.Since(r.began)
	attrs := r.attributes(status, code)

	line := make([]slog.Attr, 0, len(attrs))
	for _, one := range attrs {
		line = append(line, slog.Any(string(one.Key), one.Value.AsInterface()))
	}

	line = append(line, slog.Int64("afakt.request.duration_ms", took.Milliseconds()),
		slog.String(traceKey, TraceID(ctx)))
	if r.own {
		line = append(line, slog.String("span_id", r.span.SpanContext().SpanID().String()))
	}

	log.LogAttrs(ctx, level, "request ended", line...)
	r.Answered(status, code)
	r.http.duration.Record(ctx, took.Seconds(), metric.WithAttributes(attrs...))
}

// attributes are all that any signal says of a request, besides its time and its IDs.
func (r *Request) attributes(status int, code string) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		semconv.HTTPRequestMethodKey.String(r.method), semconv.HTTPRoute(r.route),
		semconv.HTTPResponseStatusCode(status),
	}
	if failed := errorType(status, code); failed != "" {
		attrs = append(attrs, semconv.ErrorTypeKey.String(failed))
	}

	return attrs
}

// errorType is the class of a failure of the server, or empty for any other end.
func errorType(status int, code string) string {
	switch {
	case code == Panicked:
		return code
	case status < http.StatusInternalServerError || code == "Cancelled":
		return ""
	case code != "":
		return code
	default:
		return strconv.Itoa(status)
	}
}

// bounded keeps a method that a caller made up out of the records.
func bounded(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "_OTHER"
	}
}

func newTraceID() trace.TraceID {
	var made trace.TraceID

	_, _ = rand.Read(made[:]) // It never fails.

	return made
}

// TraceID returns the ID of the trace of the request of ctx, as its answer and its log
// lines have it. A context of no request gets a new one, so that an answer never lacks it.
func TraceID(ctx context.Context) string {
	traceID := trace.SpanContextFromContext(ctx).TraceID()
	if !traceID.IsValid() {
		traceID = newTraceID()
	}

	return traceID.String()
}

// Traced returns a handler that gives each line of a request its trace_id.
func Traced(next slog.Handler) slog.Handler { return traced{next} }

type traced struct{ slog.Handler }

func (t traced) Handle(ctx context.Context, record slog.Record) error {
	traceID := trace.SpanContextFromContext(ctx).TraceID()
	has := false

	record.Attrs(func(attr slog.Attr) bool {
		has = attr.Key == traceKey

		return !has
	})

	if traceID.IsValid() && !has {
		record = record.Clone()
		record.AddAttrs(slog.String(traceKey, traceID.String()))
	}

	return errors.Join(t.Handler.Handle(ctx, record))
}

func (t traced) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traced{t.Handler.WithAttrs(attrs)}
}

func (t traced) WithGroup(name string) slog.Handler { return traced{t.Handler.WithGroup(name)} }
