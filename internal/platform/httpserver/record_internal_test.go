// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const traceIDLen = 32

type recorded struct {
	server *Server
	spans  *tracetest.SpanRecorder
	log    *logs
}

func newRecorded(t *testing.T, collected, refuse bool) recorded {
	t.Helper()

	made := recorded{server: nil, spans: tracetest.NewSpanRecorder(), log: new(logs)}
	log := slog.New(slog.NewJSONHandler(made.log,
		&slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{id}", func(writer http.ResponseWriter, request *http.Request) {
		made.server.problems.Response(writer, request, errNoRoute) // Any unmarked error.
	})
	mux.HandleFunc("GET /stream", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("one"))

		if len(made.spans.Ended()) != 0 {
			t.Error("the span of a stream ended before its completion line")
		}
	})
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})

	opts := Options{Streams: []string{"GET /stream"}, Frequent: []string{"GET /healthz"}}
	if !refuse {
		opts.Caller = func(*http.Request) (Caller, error) { return Caller{}, nil }
	}

	if collected {
		opts.Record = telemetry.NewHTTP(
			sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(made.spans)), nil,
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

// A failed request has one span and one ID: in its header, its body, both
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

	if strings.Contains(made.log.String(), secret) {
		t.Errorf("leaked request: %s", made.log)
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
// a streaming route's span ends after its completion line.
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

// hijackable is a writer whose connection a handler can take over.
type hijackable struct{ http.ResponseWriter }

func (hijackable) Hijack() (net.Conn, *bufio.ReadWriter, error) { return nil, nil, nil }

// A switch of protocols records 101, with or without a call of WriteHeader, and a stream
// that the server aborts records a failure. The histogram of durations has the same labels
// as the span. Both contain only the expected attributes when the request claims an agent.
func TestRecordEnd(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"switch": {func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusSwitchingProtocols)
		}, "Unset http.request.method=GET http.route=/ http.response.status_code=101"},
		"hijack": {func(writer http.ResponseWriter, _ *http.Request) {
			_, _, _ = http.NewResponseController(writer).Hijack()
		}, "Unset http.request.method=GET http.route=/ http.response.status_code=101"},
		"abort": {func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte("a part"))

			panic(http.ErrAbortHandler)
		}, "Error http.request.method=GET http.route=/ http.response.status_code=200" +
			" error.type=aborted"},
		"silent": {func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}, "Error http.request.method=GET http.route=/ error.type=aborted"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			spans, reader := tracetest.NewSpanRecorder(), sdkmetric.NewManualReader()
			mux := http.NewServeMux()
			mux.Handle("GET /", row.handler)

			log := new(logs)
			server := New(slog.New(slog.NewJSONHandler(log, nil)), mux, Options{
				Caller:      func(*http.Request) (Caller, error) { return Caller{}, nil },
				AgentSource: agentheader.Client,
				Record: telemetry.NewHTTP(
					sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
					sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
				),
			})
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			request.Header.Set(agentheader.Name, codexClaim+";session=test-session")

			func() {
				defer func() { _ = recover() }() // An aborted answer panics.

				server.serve(hijackable{httptest.NewRecorder()}, request)
			}()

			if !strings.Contains(log.String(), `"agent.harness":"codex"`) {
				t.Errorf("the completion log has no claim: %s", log)
			}

			made := recorded{server: server, spans: spans, log: nil}
			made.wantSpan(t, "GET / "+row.want)
			wantDuration(t, spans.Ended()[0], reader)
		})
	}
}

// wantDuration checks that the one duration has the same attributes as the span.
func wantDuration(t *testing.T, span sdktrace.ReadOnlySpan, reader sdkmetric.Reader) {
	t.Helper()

	var got metricdata.ResourceMetrics

	requireOK(t, reader.Collect(t.Context(), &got))

	metric := got.ScopeMetrics[0].Metrics[0]

	histogram, ok := metric.Data.(metricdata.Histogram[float64])
	if !ok || metric.Name != "http.server.request.duration" || len(histogram.DataPoints) != 1 {
		t.Fatalf("the metrics are %v", got.ScopeMetrics)
	}

	labels := attribute.NewSet(span.Attributes()...)
	if !labels.Equals(&histogram.DataPoints[0].Attributes) {
		t.Errorf("the labels are %v", histogram.DataPoints[0].Attributes.ToSlice())
	}
}
