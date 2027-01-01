// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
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

// A switch of protocols records 101, with or without a call of WriteHeader, and a stream
// that the server aborts records a failure. The histogram of durations has the same labels
// as the span.
func TestRecordEnd(t *testing.T) {
	t.Parallel()

	for path, row := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"/switch": {func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusSwitchingProtocols)
		}, "Unset http.response.status_code=101"},
		"/hijack": {func(writer http.ResponseWriter, _ *http.Request) {
			conn, _, err := http.NewResponseController(writer).Hijack()
			if err == nil {
				_ = conn.Close()
			}
		}, "Unset http.response.status_code=101"},
		"/abort": {func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte("a part"))

			panic(http.ErrAbortHandler)
		}, "Error error.type=aborted http.response.status_code=200"},
		"/silent": {func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}, "Error error.type=aborted"},
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			spans, reader := tracetest.NewSpanRecorder(), sdkmetric.NewManualReader()
			mux := http.NewServeMux()
			mux.Handle("GET "+path, row.handler)

			server := New(slog.New(slog.DiscardHandler), mux, Options{
				Caller: func(*http.Request) (Caller, error) { return Caller{}, nil },
				Record: telemetry.NewHTTP(
					sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
					sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
				),
			})
			ended := make(chan struct{})
			web := httptest.NewServer(http.HandlerFunc(
				func(writer http.ResponseWriter, request *http.Request) {
					defer close(ended)

					server.serve(writer, request)
				}))

			t.Cleanup(web.Close)

			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
				web.URL+path, http.NoBody)
			requireOK(t, err)

			response, err := web.Client().Do(request)
			if err == nil { // A broken answer is an error.
				_ = response.Body.Close()
			}

			<-ended

			wantRecords(t, spans, reader, path, row.want)
		})
	}
}

// wantRecords checks the status and the attributes of the one span, and that the one
// duration has the same attributes.
func wantRecords(
	t *testing.T, spans *tracetest.SpanRecorder, reader sdkmetric.Reader, path, want string,
) {
	t.Helper()

	var got metricdata.ResourceMetrics

	requireOK(t, reader.Collect(t.Context(), &got))

	histogram, ok := got.ScopeMetrics[0].Metrics[0].Data.(metricdata.Histogram[float64])
	if !ok || got.ScopeMetrics[0].Metrics[0].Name != "http.server.request.duration" ||
		len(histogram.DataPoints) != 1 || len(histogram.DataPoints[0].Bounds) == 0 {
		t.Fatalf("the metrics are %v", got.ScopeMetrics)
	}

	labels := histogram.DataPoints[0].Attributes
	span := spans.Ended()[0]
	said := []string{span.Status().Code.String()}

	for _, one := range span.Attributes() {
		if value, found := labels.Value(one.Key); !found || value != one.Value {
			t.Errorf("the duration lacks %s", one.Key)
		}

		if one.Key != "http.route" && one.Key != "http.request.method" {
			said = append(said, string(one.Key)+"="+one.Value.String())
		}
	}

	slices.Sort(said[1:])

	if line := strings.Join(said, " "); line != want || labels.Len() != len(span.Attributes()) {
		t.Errorf("%s: the span says %q with labels %v", path, line, labels.ToSlice())
	}
}
