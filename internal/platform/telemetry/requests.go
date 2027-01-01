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

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const (
	// TraceHeader is the header of a server's own answers, with the ID of the request's
	// trace.
	TraceHeader = "Afakt-Trace-Id"
	// Panicked is the code of an answer that a panic cut.
	Panicked = "panic"

	// unmatched names the span and the route of a request that no route takes.
	unmatched = "unmatched"
	traceKey  = "trace_id"
	scope     = "go.tbhb.dev/afakt/internal/platform/telemetry"
)

// HTTP records the requests that a server receives: each in a span and a log line.
type HTTP struct {
	tracer trace.Tracer
}

// NewHTTP returns the recorder that uses this provider. A nil one records no span.
func NewHTTP(tracers trace.TracerProvider) *HTTP {
	if tracers == nil {
		tracers = noop.NewTracerProvider()
	}

	return &HTTP{tracer: tracers.Tracer(scope)}
}

// requestKey is where the context of a request has its record.
type requestKey struct{}

// Request is the record of one request, from HTTP.Start until End.
type Request struct {
	span          trace.Span
	own           bool // The span isn't the caller's, so its ID names this request.
	ended         bool // The span has ended.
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
		span: span, own: made.IsValid() && made.SpanID() != parent.SpanID(),
		ended: false, recorded: false, method: method, route: route, began: began,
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
// Answered has ended it. Extra fields go only to the log. The line is at debug after Recorded.
func (r *Request) End(
	ctx context.Context,
	log *slog.Logger,
	level slog.Level,
	status int,
	code string,
	extra ...slog.Attr,
) {
	if r.recorded {
		level = slog.LevelDebug
	}

	attrs := r.attributes(status, code)

	line := make([]slog.Attr, 0, len(attrs)+len(extra))
	for _, one := range attrs {
		line = append(line, slog.Any(string(one.Key), one.Value.AsInterface()))
	}

	line = append(line, slog.Int64("afakt.request.duration_ms", time.Since(r.began).Milliseconds()),
		slog.String(traceKey, TraceID(ctx)))
	if r.own {
		line = append(line, slog.String("span_id", r.span.SpanContext().SpanID().String()))
	}

	log.LogAttrs(ctx, level, "request ended", append(line, extra...)...)
	r.Answered(status, code)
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
