// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"pgregory.net/rapid"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
)

const (
	thing        = "/thing"
	codexHarness = "codex"
	codexClaim   = "harness=" + codexHarness
	traceRoute   = "http.route"
)

// header draws the bytes of a header's value: fields, separators, bytes outside ASCII,
// values over the limit, and more of what pieces has.
func header(run *rapid.T, pieces ...string) string {
	all := slices.Concat(pieces, []string{
		"harness=", "made-up", "session=", "effort=", "xhigh", ";", "=", ",", " ", `"`, `\`,
		"\x80", "\xff", "é", "other=x", strings.Repeat("a", 2000),
	})

	return strings.Join(rapid.SliceOfN(rapid.SampledFrom(all), 0, 12).Draw(run, "header"), "")
}

// Whatever bytes the header holds, the server answers as it does without it, also to a
// caller that it refuses. Line breaks fold the header, or start another one of its name.
func TestAgentHeaderChangesNoAnswer(t *testing.T) {
	t.Parallel()

	var (
		opts  Options
		calls atomic.Int32
	)

	opts.AgentSource = agentheader.Client
	opts.Caller = func(request *http.Request) (Caller, error) {
		if request.Header.Get("X-Proof") != "yes" {
			return Caller{}, problemdetails.New(http.StatusForbidden, "NotAllowed", "no proof")
		}

		return Caller{Actor: "somebody"}, nil
	}
	server := start(t, routes(&calls, "GET "+thing, "POST "+thing), opts)
	trace := regexp.MustCompile(`"traceID":"[0-9a-f]+"`)
	answer := func(t rapidT, line string, headers ...string) reply {
		got := send(dial(t.outer, "unix", server.socket), line, "", headers...)
		if got.err != nil {
			t.run.Fatalf("%q: %v", headers, got.err)
		}

		got.header.Del("Date")
		got.header.Del(telemetry.TraceHeader)
		got.body = trace.ReplaceAllString(got.body, "")

		return got
	}

	rapid.Check(t, func(run *rapid.T) {
		line := rapid.SampledFrom([]string{
			"GET /thing", "POST /thing", "DELETE /thing", "GET /nothing",
		}).Draw(run, "line")
		proof := "X-Proof: " + rapid.SampledFrom([]string{"yes", "no"}).Draw(run, "proof")
		sent := agentheader.Name + ": " +
			header(run, "\r\n ", "\r\n\t", "\r\n"+agentheader.Name+": ")

		through := rapidT{outer: t, run: run}
		with, without := answer(through, line, proof, sent), answer(through, line, proof)

		if with.status != without.status || with.body != without.body ||
			with.close != without.close || !maps.EqualFunc(with.header, without.header,
			slices.Equal[[]string]) {
			run.Fatalf("%s with %q: %+v, and without it %+v", line, sent, with, without)
		}
	})

	// HTTP itself refuses these bytes in a header of any name, before afakt reads one.
	for _, bytes := range []string{"\x00", "\r", "\x7f", "\nx"} {
		ours := send(dial(t, "unix", server.socket), "GET "+thing, "",
			agentheader.Name+": a"+bytes)
		other := send(dial(t, "unix", server.socket), "GET "+thing, "", "X-Other: a"+bytes)

		if ours.status != other.status {
			t.Errorf("with %q: %d, and %d in another header", bytes, ours.status, other.status)
		}
	}
}

// rapidT has the test that owns the connections, and the run that fails.
type rapidT struct {
	outer *testing.T
	run   *rapid.T
}

// serveOne gives a server that logs into log one request with these headers.
func serveOne(t *testing.T, log *slog.Logger, opts Options, values ...string) {
	t.Helper()

	var calls atomic.Int32

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, thing, http.NoBody)
	request.Header[agentheader.Name] = values
	opts.Caller = func(*http.Request) (Caller, error) { return Caller{}, nil }
	New(log, routes(&calls, thing), opts).serve(httptest.NewRecorder(), request)
}

func logging() Options {
	var opts Options

	opts.AgentSource = agentheader.Client

	return opts
}

// keys returns the keys of a line of the JSON handler, each as often as it's there.
func keys(run *rapid.T, line string) []string {
	decoder := json.NewDecoder(strings.NewReader(line))

	var found []string

	_, err := decoder.Token() // The opening brace.

	for err == nil && decoder.More() {
		var key, value any

		key, err = decoder.Token()
		if err == nil {
			err = decoder.Decode(&value)
		}

		name, _ := key.(string)
		found = append(found, name)
	}

	if err != nil {
		run.Fatalf("%q: %v", line, err)
	}

	slices.Sort(found)

	return found
}

// No value breaks up a line of either format, or adds a field to it.
func TestAgentLogLineStaysWhole(t *testing.T) {
	t.Parallel()

	allowed := []string{
		"time",
		"level",
		"msg",
		traceRoute,
		"http.request.method",
		"http.response.status_code",
		"trace_id",
		"afakt.request.duration_ms",
		"agent.harness",
		"agent.session",
		"agent.session_hash",
		"agent.subagent",
		"agent.subagent_hash",
		"agent.model",
		"agent.effort",
		"agent.surface",
	}
	pair := regexp.MustCompile(`([^ =]+)=("(?:[^"\\]|\\.)*"|[^ "]*)(?: |$)`)

	rapid.Check(t, func(run *rapid.T) {
		var lines, text strings.Builder

		log := slog.New(slog.NewMultiHandler(
			slog.NewJSONHandler(&lines, nil), slog.NewTextHandler(&text, nil),
		))
		values := []string{
			header(run, "\n", "\r", "\x00", "subagent=", "model=", "surface=", " msg=x"),
			header(run, "session=other"),
		}

		serveOne(t, log, logging(), values...)

		if strings.Count(lines.String(), "\n") != 1 ||
			strings.Count(text.String(), "\n") != 1 {
			run.Fatalf("%q breaks up a line: %q %q", values, lines.String(), text.String())
		}

		got := keys(run, lines.String())
		unknown := func(key string) bool { return !slices.Contains(allowed, key) }

		if len(slices.Compact(slices.Clone(got))) != len(got) ||
			slices.ContainsFunc(got, unknown) {
			run.Fatalf("%q gives the fields %q", values, got)
		}

		plain, rest := textKeys(text.String(), pair)
		if rest != "" || !slices.Equal(plain, got) {
			run.Fatalf("%q gives the text line %q", values, text.String())
		}
	})
}

func textKeys(line string, pair *regexp.Regexp) ([]string, string) {
	var plain []string

	rest := pair.ReplaceAllStringFunc(strings.TrimSuffix(line, "\n"),
		func(each string) string {
			key, _, _ := strings.Cut(each, "=")
			plain = append(plain, key)

			return ""
		})

	slices.Sort(plain)

	return plain, rest
}

// The server's own log has each claim as it is, with the hashes of the IDs, and the
// collector gets no text that somebody chose.
func TestAgentFields(t *testing.T) {
	t.Parallel()

	const sessionID = "0199c1a2-7b3e-7c11-9a4f-2f6d1e8b5c40"

	collector := otlptest.Start(t)

	var own strings.Builder

	var program telemetry.Program

	program.Stderr = &own
	program.Lookup = func(string) (string, bool) { return collector.URL, true }

	log, providers, err := telemetry.Start(t.Context(), program)
	if err != nil || providers == nil {
		t.Fatal(err)

		return
	}

	defer providers.Stop(t.Context(), time.Second)

	spans := tracetest.NewSpanRecorder()
	opts := logging()
	opts.Record = telemetry.NewHTTP(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	serveOne(t, log, opts, "harness=claude-code:2.1.358;session="+sessionID+
		";subagent=child;model=made-up-model;effort=high;surface=made-up-surface")

	_, sent := collector.LogRecord(t, "request ended")

	for key, want := range map[string][2]string{
		traceRoute:            {thing, thing},
		"agent.harness":       {"claude-code:2.1.358", "claude-code:2.1.358"},
		"agent.session":       {sessionID, presence},
		"agent.session_hash":  {"sha-256-64:e1f0928cbe964ec6", "sha-256-64:e1f0928cbe964ec6"},
		"agent.subagent":      {"child", presence},
		"agent.subagent_hash": {"sha-256-64:ddc9e669194254ce", "sha-256-64:ddc9e669194254ce"},
		"agent.model":         {"made-up-model", presence},
		"agent.effort":        {"high", "high"},
		"agent.surface":       {"made-up-surface", presence},
	} {
		if !strings.Contains(own.String(), `"`+key+`":"`+want[0]+`"`) {
			t.Errorf("the server's log has no %s %q: %s", key, want[0], own.String())
		}

		if sent[key] != want[1] {
			t.Errorf("the collector gets %s %q, want %q", key, sent[key], want[1])
		}
	}

	err = providers.Meters.ForceFlush(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(collector.Metrics) != 0 {
		t.Error("a request with claims sent metrics")
	}

	checkAgentSpan(t, spans)
}

func checkAgentSpan(t *testing.T, spans *tracetest.SpanRecorder) {
	t.Helper()

	ended := spans.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended %d spans, want one", len(ended))
	}

	for _, field := range ended[0].Attributes() {
		switch string(field.Key) {
		case "http.request.method", traceRoute, "http.response.status_code":
		default:
			t.Errorf("the span has an unexpected field %q", field.Key)
		}
	}
}

// Of a harness, the collector gets only one of the trailers, with a version.
func TestAgentHarnessForCollector(t *testing.T) {
	t.Parallel()

	for harness, want := range map[string]string{
		codexHarness: codexHarness, "codex:0.180.0": "codex:0.180.0",
		"antigravity:1.6.7-rc.1": "antigravity:1.6.7-rc.1",
		"vim":                    presence, "codex:made-up": presence, "codex:1.0/home": presence,
		"made-up-codex": presence,
	} {
		var claims agentheader.Claims

		claims.Harness = harness

		got := make([]any, 0, 1)
		for _, attr := range agentAttrs(claims) {
			got = append(got, attr.Value.Any())
		}

		if !slices.Equal(got, []any{claimed{value: harness, exported: want}}) {
			t.Errorf("of %q the fields are %+v", harness, got)
		}
	}
}

// The line has claims only on a listener that asks for them, even after a panic.
// It has no path that the mux took from the caller.
func TestAgentLogLines(t *testing.T) {
	t.Parallel()

	var silent Options

	for name, test := range map[string]struct {
		opts     Options
		values   []string
		hasClaim bool
	}{
		"a claim":             {logging(), []string{codexClaim}, true},
		"no header":           {logging(), nil, false},
		"nothing to read":     {logging(), []string{"made-up"}, false},
		"another listener":    {silent, []string{codexClaim}, false},
		"the first of two":    {logging(), []string{"", codexClaim}, false},
		"a harness left out":  {logging(), []string{"session=s"}, true},
		"a repeated harness":  {logging(), []string{"harness=codex;harness=agy"}, true},
		"a value over limits": {logging(), []string{"model=" + strings.Repeat("a", 129)}, false},
	} {
		var lines strings.Builder

		serveOne(t, slog.New(slog.NewJSONHandler(&lines, nil)), test.opts, test.values...)

		if strings.Count(lines.String(), "\n") != 1 ||
			strings.Contains(lines.String(), `"agent.`) != test.hasClaim {
			t.Errorf("%s: %s", name, lines.String())
		}
	}

	var lines strings.Builder

	log := slog.New(slog.NewJSONHandler(&lines, nil))

	mux := http.NewServeMux()
	mux.HandleFunc(thing, func(http.ResponseWriter, *http.Request) { panic("a test") })
	mux.Handle("/tree/{id}/", http.NotFoundHandler())

	opts := logging()
	opts.Caller = func(*http.Request) (Caller, error) { return Caller{}, nil }
	server := New(log, mux, opts)

	for _, path := range []string{thing, "/tree/made-up"} {
		method := http.MethodGet
		if path != thing {
			method = http.MethodConnect
		}

		request := httptest.NewRequestWithContext(t.Context(), method, "http://afakt"+path,
			http.NoBody)
		request.Header.Set(agentheader.Name, codexClaim)
		server.serve(httptest.NewRecorder(), request)
	}

	got := lines.String()
	if strings.Count(got, `"agent.harness":"codex"`) != 2 ||
		!strings.Contains(got, `"http.route":"/thing"`) || strings.Contains(got, "/tree/made-up") {
		t.Errorf("the lines are %s", got)
	}
}
