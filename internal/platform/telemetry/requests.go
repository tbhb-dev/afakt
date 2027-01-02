// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What a server records of each request that it receives.

package telemetry

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	nometric "go.opentelemetry.io/otel/metric/noop"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const (
	// TraceHeader is the header of a server's own answers, with the ID of the request's
	// trace.
	TraceHeader = "Afakt-Trace-Id"
	// Panicked is the code of an answer that a panic cut.
	Panicked = "panic"
	// Aborted is the code of an answer that its handler broke off.
	Aborted = "aborted"

	// unmatched names the span and the route of a request that no route takes.
	unmatched = "unmatched"
	traceKey  = "trace_id"
	scope     = "go.tbhb.dev/afakt/internal/platform/telemetry"
)

// HTTP records the requests that a server receives: each in a span, a log line and the
// histogram of durations.
type HTTP struct {
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

// NewHTTP returns the recorder that uses these providers. A nil one records nothing of its
// kind.
func NewHTTP(tracers trace.TracerProvider, meters metric.MeterProvider) *HTTP {
	if tracers == nil {
		tracers = noop.NewTracerProvider()
	}

	if meters == nil {
		meters = nometric.NewMeterProvider()
	}

	duration, err := meters.Meter(scope).Float64Histogram("http.server.request.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of HTTP server requests."),
		metric.WithExplicitBucketBoundaries(buckets()...))
	if err != nil {
		otel.Handle(err) // The name is constant, and the instrument still works.
	}

	return &HTTP{tracer: tracers.Tracer(scope), duration: duration}
}

// buckets are the limits in seconds that OpenTelemetry's conventions advise for a server,
// and longer ones for long polls and model requests.
func buckets() []float64 {
	return []float64{
		.005, .01, .025, .05, .075, .1, .25, .5, .75, 1, 2.5, 5, 7.5, 10, 30, 60, 120, 300,
	}
}

// Requests returns the recorder of a server's requests that sends to the collector. Without
// providers, it sends nothing.
func (p *Providers) Requests() *HTTP {
	if p == nil {
		return NewHTTP(nil, nil)
	}

	return NewHTTP(p.Tracers, p.Meters)
}

// requestKey is where the context of a request has its record.
type requestKey struct{}

// Request is the record of one request, from HTTP.Start until End.
type Request struct {
	span          trace.Span
	duration      metric.Float64Histogram
	own           bool // The span isn't the caller's, so its ID names this request.
	recorded      bool // Another line of the log ends the request.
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
		span: span, duration: h.duration, own: made.IsValid() && made.SpanID() != parent.SpanID(),
		recorded: false, method: method, route: route, began: began,
	}

	if !made.HasTraceID() { // No provider, and no caller with a trace.
		var config trace.SpanContextConfig

		config.TraceID = newTraceID()
		ctx = trace.ContextWithSpanContext(ctx, trace.NewSpanContext(config))
	}

	return context.WithValue(ctx, requestKey{}, record), record
}

// Recorded says that the caller writes the line of the log that ends the request of ctx, so
// that the request's own line is at debug. It returns the ID for the caller's line.
func Recorded(ctx context.Context) string {
	if record, ok := ctx.Value(requestKey{}).(*Request); ok {
		record.recorded = true
	}

	return TraceID(ctx)
}

// End ends the record of a request with the status of its answer, or 0 if none went out, and
// the code of its problem, or an empty one. It writes the log line with any extra fields
// while the span is active, then ends the span and records the duration. The line is at
// debug after Recorded.
func (r *Request) End(
	ctx context.Context, log *slog.Logger, level slog.Level, status int, code string,
	extra ...slog.Attr,
) {
	if r.recorded {
		level = slog.LevelDebug
	}

	attrs, took := r.attributes(status, code), time.Since(r.began)

	line := make([]slog.Attr, 0, len(attrs)+len(extra))
	for _, one := range attrs {
		line = append(line, slog.Any(string(one.Key), one.Value.AsInterface()))
	}

	line = append(line, slog.Int64("afakt.request.duration_ms", took.Milliseconds()),
		slog.String(traceKey, TraceID(ctx)))
	if r.own {
		line = append(line, slog.String("span_id", r.span.SpanContext().SpanID().String()))
	}

	log.LogAttrs(ctx, level, "request ended", append(line, extra...)...)
	r.span.SetAttributes(attrs...)

	if failed := errorType(status, code); failed != "" {
		r.span.SetStatus(codes.Error, failed)
	}

	r.span.End()
	r.duration.Record(ctx, took.Seconds(), metric.WithAttributes(attrs...))
}

// attributes are all that any signal says of a request, besides its time and its IDs. Each
// has a value from a closed set.
func (r *Request) attributes(status int, code string) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		semconv.HTTPRequestMethodKey.String(r.method), semconv.HTTPRoute(r.route),
	}
	if status != 0 {
		attrs = append(attrs, semconv.HTTPResponseStatusCode(status))
	}

	if failed := errorType(status, code); failed != "" {
		attrs = append(attrs, semconv.ErrorTypeKey.String(failed))
	}

	return attrs
}

// errorType is the class of a failure of the server, or empty for any other end.
func errorType(status int, code string) string {
	switch {
	case code == Panicked || code == Aborted:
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

// TraceParent returns the W3C traceparent of the span of ctx, for [Resume]. It's empty without one.
func TraceParent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)

	return carrier.Get("traceparent")
}

// Resume returns ctx in the trace of a saved traceparent, and of no span that ctx already has.
func Resume(ctx context.Context, saved string) context.Context {
	ctx = trace.ContextWithSpanContext(ctx, trace.SpanContext{})

	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": saved})
}
