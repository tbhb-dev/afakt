// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

var errBroke = errors.New("it broke")

// recorded is a server whose records a test reads. Its routes fail, refuse, and stream.
type recorded struct {
	server *Server
	spans  *tracetest.SpanRecorder
	meters *sdkmetric.ManualReader
	log    *logs
}

func newRecorded(t *testing.T, collected bool) recorded {
	t.Helper()

	made := recorded{
		server: nil, spans: tracetest.NewSpanRecorder(),
		meters: sdkmetric.NewManualReader(), log: new(logs),
	}
	log := slog.New(telemetry.Traced(slog.NewJSONHandler(made.log,
		&slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil})))
	problems := problemdetails.Errors{Log: log}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{id}", func(writer http.ResponseWriter, request *http.Request) {
		log.InfoContext(request.Context(), "looking")
		problems.Response(writer, request, errBroke)
	})
	mux.HandleFunc("GET /stream", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("one"))

		if len(made.spans.Ended()) != 1 {
			t.Error("the span of a stream didn't end when its answer started")
		}
	})
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})

	opts := Options{
		Streams: []string{"GET /stream"}, Frequent: []string{"GET /healthz"},
		Caller: func(*http.Request) (Caller, error) { return Caller{}, nil },
	}
	if collected {
		opts.Record = telemetry.NewHTTP(
			sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(made.spans)),
			sdkmetric.NewMeterProvider(sdkmetric.WithReader(made.meters)),
		)
	}

	made.server = New(log, mux, opts)

	return made
}

// ask makes one request, and returns its answer's trace ID, its body's, and its log lines.
func (r recorded) ask(
	t *testing.T, path, traceparent string,
) (string, string, []map[string]any) {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
	if traceparent != "" {
		request.Header.Set("Traceparent", traceparent)
		request.Header.Set("Tracestate", "a="+secret)
	}

	request.Header.Set("X-Request-ID", secret)

	answered := httptest.NewRecorder()
	r.server.serve(answered, request)

	body := map[string]any{}
	_ = json.Unmarshal(answered.Body.Bytes(), &body) // Only a problem has one.
	traceID, _ := body["traceID"].(string)

	lines := []map[string]any{}

	for raw := range strings.Lines(r.log.String()) {
		line := map[string]any{}

		requireOK(t, json.Unmarshal([]byte(raw), &line))

		lines = append(lines, line)
	}

	return answered.Header().Get(telemetry.TraceHeader), traceID, lines
}

// described is all that the one span says, besides its times and its IDs.
func (r recorded) described(t *testing.T) string {
	t.Helper()

	ended := r.spans.Ended()
	if len(ended) != 1 {
		t.Fatalf("%d spans", len(ended))
	}

	var text strings.Builder

	span := ended[0]
	text.WriteString(span.Name() + " " + span.Status().Code.String() +
		span.SpanContext().TraceState().String())

	for _, one := range span.Attributes() {
		text.WriteString(" " + string(one.Key) + "=" + one.Value.String())
	}

	return text.String()
}

// A failed request has one span and one log line with the IDs of its answer.
func TestRecordFailure(t *testing.T) {
	t.Parallel()

	made := newRecorded(t, true)
	header, body, lines := made.ask(t, "/things/"+secret+"?q="+secret, "")

	const want = "GET /things/{id} Error http.request.method=GET http.route=/things/{id}" +
		" http.response.status_code=500 error.type=InternalError"
	if got := made.described(t); got != want {
		t.Errorf("the span says %q", got)
	}

	ids := made.spans.Ended()[0].SpanContext()
	if header != ids.TraceID().String() || body != header {
		t.Errorf("header %s, body %s, span %s", header, body, ids.TraceID())
	}

	// The handler's line, the line of the failure, and the line at the end.
	if len(lines) != 3 || lines[2]["msg"] != "request ended" ||
		lines[2]["span_id"] != ids.SpanID().String() {
		t.Fatalf("the log has %v", lines)
	}

	for _, line := range lines {
		if line["trace_id"] != header {
			t.Errorf("a line without the trace ID %s: %v", header, line)
		}
	}

	made.measured(t)
}

// measured checks the histogram of a failed request, and that no record quotes it.
func (r recorded) measured(t *testing.T) {
	t.Helper()

	var all metricdata.ResourceMetrics

	requireOK(t, r.meters.Collect(t.Context(), &all))

	points := fmt.Sprint(all.ScopeMetrics)
	for _, text := range []string{"http.server.request.duration", "/things/{id}", "500"} {
		if !strings.Contains(points, text) {
			t.Errorf("the metrics lack %s: %s", text, points)
		}
	}

	if strings.Contains(points+r.log.String(), secret) {
		t.Error("a record quotes the request")
	}
}

// A caller's trace goes on, also if the caller doesn't sample it.
func TestRecordCaller(t *testing.T) {
	t.Parallel()

	const trace, parent = "0af7651916cd43dd8448eb211c80319c", "b7ad6b7169203331"

	made := newRecorded(t, true)
	header, body, _ := made.ask(t, "/nowhere", "00-"+trace+"-"+parent+"-00")

	const want = "unmatched Unset http.request.method=GET http.route=unmatched" +
		" http.response.status_code=404"
	if got := made.described(t); got != want {
		t.Errorf("the span says %q", got)
	}

	span := made.spans.Ended()[0]
	if header != trace || body != trace || span.SpanContext().TraceID().String() != trace ||
		span.Parent().SpanID().String() != parent {
		t.Errorf(
			"header %s, body %s, span %v of %v",
			header,
			body,
			span.SpanContext(),
			span.Parent(),
		)
	}
}

// Without a provider, a request still has one ID, and a frequent route logs at debug.
func TestRecordWithoutProvider(t *testing.T) {
	t.Parallel()

	const caller = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

	made := newRecorded(t, false)
	header, body, lines := made.ask(t, "/nowhere", "")

	if len(header) != 32 || body != header || lines[0]["trace_id"] != header ||
		lines[0]["span_id"] != nil {
		t.Errorf("header %s, body %s, log %v", header, body, lines)
	}

	header, _, lines = made.ask(t, "/healthz", caller)
	if !strings.Contains(caller, header) || lines[1]["level"] != slog.LevelDebug.String() ||
		lines[1]["span_id"] != nil {
		t.Errorf("header %s, log %v", header, lines[1])
	}

	first, second := telemetry.TraceID(t.Context()), telemetry.TraceID(t.Context())
	if first == second {
		t.Error("two contexts of no request share an ID")
	}
}

// The line of a stream comes after its span has ended, with its IDs.
func TestRecordStream(t *testing.T) {
	t.Parallel()

	made := newRecorded(t, true)

	_, _, lines := made.ask(t, "/stream", "")
	if lines[0]["level"] != slog.LevelInfo.String() ||
		lines[0]["span_id"] != made.spans.Ended()[0].SpanContext().SpanID().String() {
		t.Errorf("the log has %v", lines)
	}
}
