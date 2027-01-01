// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"encoding/json"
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

	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const traceIDLen = 32

type recorded struct {
	server *Server
	spans  *tracetest.SpanRecorder
	meters *sdkmetric.ManualReader
	log    *logs
}

func newRecorded(t *testing.T, collected, refuse bool) recorded {
	t.Helper()

	made := recorded{
		server: nil, spans: tracetest.NewSpanRecorder(),
		meters: sdkmetric.NewManualReader(), log: new(logs),
	}
	log := slog.New(slog.NewJSONHandler(made.log,
		&slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{id}", func(writer http.ResponseWriter, request *http.Request) {
		if marked, ok := writer.(interface{ Problem(code string) }); ok {
			marked.Problem("InternalError")
		}

		made.server.problems.Response(writer, request, errNoRoute) // Any unmarked error.
	})
	mux.HandleFunc("GET /stream", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("one"))

		if len(made.spans.Ended()) != 1 {
			t.Error("the span of a stream didn't end when its answer started")
		}
	})
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})

	opts := Options{Streams: []string{"GET /stream"}, Frequent: []string{"GET /healthz"}}
	if !refuse {
		opts.Caller = func(*http.Request) (Caller, error) { return Caller{}, nil }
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

func (r recorded) ask(t *testing.T, path, traceparent string) (string, map[string]any) {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
	if traceparent != "" {
		request.Header.Set("Traceparent", traceparent)
		request.Header.Set("Tracestate", "a="+secret)
	}

	request.Header.Set("X-Request-ID", secret)

	answered := httptest.NewRecorder()
	r.server.serve(answered, request)

	rows := strings.Split(strings.TrimSpace(r.log.String()), "\n")
	line := map[string]any{}

	requireOK(t, json.Unmarshal([]byte(rows[len(rows)-1]), &line))
	line["body"] = answered.Body.String()

	return answered.Header().Get(telemetry.TraceHeader), line
}

func (r recorded) wantSpan(t *testing.T, want string) (string, string, string) {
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

	if got := text.String(); got != want {
		t.Errorf("the span says %q, want %q", got, want)
	}

	ids := span.SpanContext()

	return ids.TraceID().String(), ids.SpanID().String(), span.Parent().SpanID().String()
}

// A failed request has one span, one duration, and one ID: in its header, its body, both
// of its log lines, and its span.
func TestRecordFailure(t *testing.T) {
	t.Parallel()

	made := newRecorded(t, true, false)
	header, line := made.ask(t, "/things/"+secret+"?q="+secret, "")
	traceID, spanID, _ := made.wantSpan(t, "GET /things/{id} Error http.request.method=GET"+
		" http.route=/things/{id} http.response.status_code=500 error.type=InternalError")

	if header != traceID || line["msg"] != "request ended" ||
		line["trace_id"] != header || line["span_id"] != spanID ||
		strings.Count(made.log.String()+fmt.Sprint(line["body"]), header) != 3 {
		t.Fatalf("header %s, span %s/%s, log %v", header, traceID, spanID, line)
	}

	var all metricdata.ResourceMetrics

	requireOK(t, made.meters.Collect(t.Context(), &all))

	points := fmt.Sprint(all.ScopeMetrics)
	if !strings.Contains(points, "http.server.request.duration") ||
		!strings.Contains(points, "/things/{id}") ||
		strings.Contains(points+made.log.String(), secret) {
		t.Errorf("bad metrics or leaked request: %s", points)
	}
}

// Refused and unmatched requests record cleanly and continue even an unsampled parent trace.
func TestRecordRefused(t *testing.T) {
	t.Parallel()

	const trace, parent = "0af7651916cd43dd8448eb211c80319c", "b7ad6b7169203331"

	refused := newRecorded(t, true, true) // SocketUser refuses requests outside a Unix socket.
	header, line := refused.ask(t, "/things/1", "00-"+trace+"-"+parent+"-00")
	traceID, _, gotParent := refused.wantSpan(t, "GET /things/{id} Unset http.request.method=GET"+
		" http.route=/things/{id} http.response.status_code=403")

	if header != trace || traceID != trace || gotParent != parent || line["trace_id"] != trace {
		t.Errorf("header %s, trace %s of %s, log %v", header, traceID, gotParent, line)
	}

	unmatched := newRecorded(t, true, false)
	_, _ = unmatched.ask(t, "/nowhere", "")
	unmatched.wantSpan(t, "unmatched Unset http.request.method=GET"+
		" http.route=unmatched http.response.status_code=404")
}

// Without a provider, requests still get trace IDs and debug logs for frequent routes;
// streaming routes end their span when the answer starts.
func TestRecordWithoutProviderAndStream(t *testing.T) {
	t.Parallel()

	const caller = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

	plain := newRecorded(t, false, false)
	header, line := plain.ask(t, "/nowhere", "")

	if len(header) != traceIDLen || line["trace_id"] != header || line["span_id"] != nil {
		t.Errorf("header %s, log %v", header, line)
	}

	header, line = plain.ask(t, "/healthz", caller)
	if !strings.Contains(caller, header) || line["level"] != slog.LevelDebug.String() ||
		line["span_id"] != nil {
		t.Errorf("header %s, log %v", header, line)
	}

	first, second := telemetry.TraceID(t.Context()), telemetry.TraceID(t.Context())
	if first == second {
		t.Error("two contexts of no request share an ID")
	}

	streamed := newRecorded(t, true, false)
	_, line = streamed.ask(t, "/stream", "")

	if line["level"] != slog.LevelInfo.String() ||
		line["span_id"] != streamed.spans.Ended()[0].SpanContext().SpanID().String() {
		t.Errorf("stream log %v", line)
	}
}
