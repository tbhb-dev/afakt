// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Model requests on the workload API of a running server: an ordinary day, and what
// must never happen. Their names start with TestWorkloadAPI, so that CI's jobs for
// macOS and Windows run them.

package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	modelsproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const harnessParent = "00-4bf92f3577b34da6a3ce929d0e0e4736-b7ad6b7169203331-01"

type modelTransport func(*http.Request) (*http.Response, error)

func (send modelTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

func (rig *modelRig) connectProxy(ctx context.Context, log *slog.Logger) (*tls.Conn, <-chan error) {
	t := rig.t
	t.Helper()

	token := rig.modelToken(rig.claims(primary))
	proxy, err := modelsproxy.New(modelsproxy.Deps{
		Log: log, Profile: primary, Hosts: nil,
		Server: modelTransport(func(request *http.Request) (*http.Response, error) {
			sent := request.Clone(request.Context())
			sent.URL.Host = strings.TrimPrefix(rig.workloads, "https://")
			sent.Header.Set("Authorization", "Bearer "+token)

			return rig.client.Transport.RoundTrip(sent)
		}),
	})
	if err != nil || proxy == nil {
		t.Fatal(err)

		return nil, nil
	}

	done := make(chan error, 1)
	go func() { done <- proxy.Run(ctx) }()

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(proxy.CertificatePEM()) {
		t.Fatal("the proxy has no certificate")
	}

	raw, err := proxy.Dial(ctx, egress.ModelName, 443)
	if err != nil {
		t.Fatal(err)
	}

	config := new(tls.Config)
	config.RootCAs, config.ServerName, config.MinVersion = roots, egress.ModelName, tls.VersionTLS12
	return tls.Client(raw, config), done
}

func TestWorkloadAPIModelContinuesProxyTrace(t *testing.T) {
	t.Parallel()

	collector := otlptest.Start(t)
	rig := startModelsWithCollector(t, collector.URL)
	provider := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header()["X-Provider-Trace"] = request.Header.Values("Traceparent")
		writer.WriteHeader(http.StatusServiceUnavailable)
	})
	rig.provider.instead.Store(&provider)

	var logs serverLog

	ctx, cancel := context.WithTimeout(t.Context(), cutLimit)
	defer cancel()

	conn, done := rig.connectProxy(ctx, slog.New(slog.NewJSONHandler(&logs, nil)))
	defer func() { _ = conn.Close() }()

	reader := bufio.NewReader(conn)

	for _, test := range []struct{ sent, want []string }{
		{nil, nil},
		{[]string{"Traceparent: " + harnessParent}, []string{harnessParent}},
	} {
		_, err := io.Copy(conn, harnessRequest(whole, test.sent...))
		if err != nil {
			t.Fatal(err)
		}

		response, err := http.ReadResponse(reader, nil)
		if err != nil || response == nil {
			t.Fatal(err)

			return
		}

		_, err = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()

		forwarded := response.Header.Values("X-Provider-Trace")
		if err != nil || response.StatusCode != http.StatusServiceUnavailable ||
			!slices.Equal(forwarded, test.want) {
			t.Fatalf("model status = %d, provider traceparent = %v, want %v: %v",
				response.StatusCode, forwarded, test.want, err)
		}
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	rig.stop()

	line := regexp.MustCompile(`"msg":"model request","trace_id":"([a-f0-9]{32})"`)
	traces := line.FindAllStringSubmatch(logs.String(), -1)

	if len(traces) != 2 || traces[0][1] == traces[1][1] {
		t.Fatalf("proxy log = %s, want two distinct trace IDs", &logs)
	}

	traceID := traces[1][1]
	ended := regexp.MustCompile(`"msg":"model request".*"trace_id":"` + traceID + `"`)
	name := collector.Span(t, traceID)

	if traceID == harnessParent[3:35] || !ended.MatchString(rig.log.String()) ||
		name != "POST "+modelPath {
		t.Errorf("proxy trace %s: server span = %q, completion line found = %t",
			traceID, name, ended.MatchString(rig.log.String()))
	}
}

// Never: somebody else's sign-in. Nothing that a request says changes the workload
// or the profile, and neither does a later change of the workload's spec.
func TestWorkloadAPIModelNeverAnotherSignIn(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	mine, theirs := rig.claims(primary), rig.claims(secondary)
	tokens := map[string]string{signInOne: rig.modelToken(mine), signInTwo: rig.modelToken(theirs)}

	check := func(name, signIn string, other claimed, profile string) {
		t.Helper()

		claiming := func(request *http.Request) {
			request.Header.Set("Afakt-Workload-Id", other.workload)
			request.Header.Set("Afakt-Profile", profile)
			request.Header.Add("Afakt-Profile", profile)
			request.Header.Set("Afakt-Workload-Instance", other.instance)
			request.URL.RawQuery = "workload=" + other.workload + "&profile=" + profile
			request.Host = other.workload
		}

		for how, send := range map[string]func() modelAnswer{
			"a plain request": func() modelAnswer {
				return rig.ask(tokens[signIn], harnessRequest(whole))
			},
			"headers and an address": func() modelAnswer {
				return rig.ask(tokens[signIn], harnessRequest(whole), claiming)
			},
			"the harness's own head and body": func() modelAnswer {
				return rig.ask(tokens[signIn], harnessRequest(whole,
					"Afakt-Workload-Id: "+other.workload, "Afakt-Profile: "+profile))
			},
		} {
			got := send()
			if got.broke != nil || got.status != http.StatusOK || got.body != wholeAnswer {
				t.Fatalf("%s, %s: %s", name, how, got)
			}

			call := rig.provider.next(t)
			if call.authorization != "Bearer "+signIn || call.path != "/v1/messages?beta=true" {
				t.Errorf("%s, %s: the provider got %q at %s", name, how, call.authorization,
					call.path)
			}
		}
	}

	check("mine", signInOne, theirs, secondary)
	check("theirs", signInTwo, mine, primary)

	// The spec of a workload has another profile by now. Its instance keeps the one
	// that it started with.
	rig.execute("workloads", `UPDATE workloads SET spec =
		json_set(spec, '$.llmProfile', '`+secondary+`') WHERE id = (SELECT workload_id
		FROM workload_instances WHERE id = '`+mine.instance+`')`)
	check("after a change of the spec", signInOne, theirs, secondary)

	rig.checkNothingRecorded()
}

// Never: a model for the wrong token. None of these reaches the provider or the
// secret store.
func TestWorkloadAPIModelNeverForAnotherToken(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	good := rig.modelToken(rig.claims(primary))
	tokens := wrongTokens(rig, good)
	certified := rig.showing(rig.member.token.bundle, rig.member.certificate, new(int))
	calls, asked := rig.provider.calls.Load(), rig.store.asked.Load()

	for name, test := range tokens {
		got := rig.ask(test.token, harnessRequest(whole), test.change)
		if !got.is(test.status, test.code) {
			t.Errorf("%s: %s, want %d %s", name, got, test.status, test.code)
		}

		if test.status == http.StatusForbidden && got.header.Get("X-Should-Retry") != "false" {
			t.Errorf("%s: the harness would try again", name)
		}
	}

	proxy := rig.client
	rig.client = certified
	got := rig.ask("", harnessRequest(whole))
	rig.client = proxy

	if !got.is(http.StatusUnauthorized, tokenInvalid) {
		t.Errorf("a worker's certificate alone: %s", got)
	}

	if now := rig.provider.calls.Load(); now != calls {
		t.Errorf("%d requests reached the provider", now-calls)
	}

	if now := rig.store.asked.Load(); now != asked {
		t.Errorf("the gateway asked the secret store %d times", now-asked)
	}

	// With a valid token, only the provider's headers reach the caller.
	want := http.Header{
		"Afakt-Trace-Id": {"of-the-provider"}, "Content-Type": {"text/event-stream"},
		"Content-Length": {strconv.Itoa(len(wholeAnswer))},
		"Date":           {"Fri, 01 Jan 2027 00:00:00 GMT"},
	}
	answer := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		maps.Copy(writer.Header(), want)
		_, _ = io.WriteString(writer, wholeAnswer)
	})
	rig.provider.instead.Store(&answer)

	got = rig.ask(good, harnessRequest(whole))
	if got.body != wholeAnswer || !maps.EqualFunc(got.header, want, slices.Equal) {
		t.Errorf("the good token: %s %v, want headers %v", got, got.header, want)
	}

	rig.checkNothingRecorded()
}

// wrongToken is what a request shows instead of a token for models of a current
// instance, and the refusal for it.
type wrongToken struct {
	token, code string
	status      int
	change      func(*http.Request)
}

// wrongTokens makes each of them. good is a token that works.
func wrongTokens(rig *modelRig, good string) map[string]wrongToken {
	rig.t.Helper()

	ofTheAPI := rig.claims(primary).token()

	ended := rig.claims(primary)
	ofEnded := rig.modelToken(ended)
	ended.end()

	superseded := rig.claims(primary)
	ofSuperseded := rig.modelToken(superseded)
	startNewer(rig.t, superseded)
	// The first instance is open again, so its worker has no room.
	superseded.holder.instances = append(superseded.holder.instances,
		worker.WorkerReportInstance{
			Id: superseded.instance, Reservation: superseded.reservation,
			Phase: worker.WorkerReportInstancePhaseRunning, StartedAt: nil, Progress: nil,
		})

	removed := rig.claims(primary)
	ofRemoved := rig.modelToken(removed)
	removed.forceRemoval()

	// The server gives no such token, so this one is signed by hand.
	claims := claimsOf(rig.t, rig.claims("").token())
	claims["aud"] = claimsOf(rig.t, good)["aud"]
	delete(claims, vouchedClaim)
	withoutProfile := rig.signed(good, claims)

	same := func(*http.Request) {}
	twice := func(request *http.Request) { request.Header.Add("Authorization", "Bearer "+good) }
	unproven := func(token string) wrongToken {
		return wrongToken{token, tokenInvalid, http.StatusUnauthorized, same}
	}
	gone := func(token string) wrongToken {
		return wrongToken{token, otherInstance, http.StatusForbidden, same}
	}

	return map[string]wrongToken{
		"a token for the workload API": unproven(ofTheAPI),
		"no token":                     unproven(""),
		"text":                         unproven("junk"),
		"two tokens":                   {good, tokenInvalid, http.StatusUnauthorized, twice},
		"an ended instance":            gone(ofEnded),
		"a superseded instance":        gone(ofSuperseded),
		"a removed worker":             gone(ofRemoved),
		"an instance without one": {
			withoutProfile, "profile-missing", http.StatusForbidden, same,
		},
	}
}

// cutRig has a request of an instance that no end touches, which has to go on.
type cutRig struct {
	*modelRig

	other stream
}

// broken expects the answer of an ended instance to break off in time.
func (r cutRig) broken(name string, done <-chan modelAnswer) {
	r.t.Helper()

	got := answered(r.t, done, cutLimit)
	if got.broke == nil {
		r.t.Errorf("%s: a clean end: %s", name, got)
	}

	r.other.goesOn(r.t)
}

// Never: a request that outlives its instance, wherever it is. Another instance's
// request goes on.
func TestWorkloadAPIModelEndsWithItsInstance(t *testing.T) {
	t.Parallel()

	rig := cutRig{modelRig: startModels(t), other: stream{call: nil, body: nil}}
	rig.other = rig.stream(rig.modelToken(rig.claims(secondary)))

	// The first of the profile, so that the gateway doesn't have its secret yet.
	rig.endsAtTheSecret()
	rig.endsInTheBody()
	rig.endsBeforeTheAnswer()

	rig.endsInTheAnswer("in the middle of the answer", claimed.end)
	rig.endsInTheAnswer("when somebody removes the worker", claimed.forceRemoval)

	rig.checkNothingRecorded()
}

func (r cutRig) endsAtTheSecret() {
	r.t.Helper()

	mine := r.claims(primary)
	hold := make(chan struct{})
	r.store.hold.Store(&hold)

	calls := r.provider.calls.Load()
	done := r.later(r.modelToken(mine), harnessRequest("stream"))
	<-r.store.waiting
	mine.end()
	r.broken("while it waits for a secret", done)
	r.store.hold.Store(nil)
	close(hold)

	if now := r.provider.calls.Load(); now != calls {
		r.t.Errorf("%d requests reached the provider", now-calls)
	}
}

func (r cutRig) endsInTheBody() {
	r.t.Helper()

	mine := r.claims(primary)

	body, writer := io.Pipe()

	r.t.Cleanup(func() { _ = writer.Close() })

	calls, asked := r.provider.calls.Load(), r.store.asked.Load()
	done := r.later(r.modelToken(mine), body)

	_, err := io.WriteString(writer, harnessHead(100)+"half")
	if err != nil {
		r.t.Fatal(err)
	}

	// The gateway looks the profile up after the head, and then reads the body.
	for deadline := time.Now().Add(startLimit); r.store.asked.Load() == asked; {
		if time.Now().After(deadline) {
			r.t.Fatal("the gateway didn't read the head")
		}

		time.Sleep(time.Millisecond)
	}

	mine.end()
	r.broken("while its body arrives", done)

	if now := r.provider.calls.Load(); now != calls {
		r.t.Errorf("%d requests reached the provider", now-calls)
	}
}

func (r cutRig) endsBeforeTheAnswer() {
	r.t.Helper()

	mine := r.claims(primary)
	done := r.later(r.modelToken(mine), harnessRequest("stream"))
	call := r.provider.next(r.t)

	mine.end()
	r.broken("before the first byte", done)
	closedWithin(r.t, call)
}

func (r cutRig) endsInTheAnswer(name string, end func(claimed)) {
	r.t.Helper()

	mine := r.claims(primary)
	running := r.stream(r.modelToken(mine))
	end(mine)

	rest := make(chan modelAnswer, 1)

	go func() {
		rest <- opened{
			status: http.StatusOK, header: nil, body: running.body, err: nil,
		}.read()
	}()

	r.broken(name, rest)
	closedWithin(r.t, running.call)
}

// starts are many instances, and the model requests for them.
type starts struct {
	rig     *modelRig
	mine    []claimed
	tokens  []string
	results []<-chan modelAnswer
}

func newStarts(rig *modelRig, instances int) *starts {
	rig.t.Helper()

	made := &starts{rig: rig, mine: nil, tokens: nil, results: nil}

	for range instances {
		mine := rig.claims(primary)
		made.mine = append(made.mine, mine)
		made.tokens = append(made.tokens, rig.modelToken(mine))
	}

	return made
}

// start sends one request for an instance, delay after the channel is closed.
func (s *starts) start(instance int, after <-chan struct{}, delay time.Duration) {
	done := make(chan modelAnswer, 1)
	s.results = append(s.results, done)

	go func() {
		<-after
		time.Sleep(delay)

		done <- s.rig.send(s.tokens[instance], harnessRequest("stream")).read()
	}()
}

// check expects each request to be refused or broken off, and returns how many
// were refused.
func (s *starts) check() int {
	s.rig.t.Helper()

	refused := 0

	for _, done := range s.results {
		got := answered(s.rig.t, done, cutLimit)

		switch {
		case got.is(http.StatusForbidden, otherInstance):
			refused++
		case got.broke == nil:
			s.rig.t.Errorf("a request of an ended instance: %s", got)
		}
	}

	return refused
}

// Never: a request that stays open because its instance ended while it started. Many
// ends and many starts happen at the same moment, with other requests already open.
// No answer of the provider ever ends, so a complete one would be a clean end of
// half an answer.
func TestWorkloadAPIModelEndsAtTheStart(t *testing.T) {
	t.Parallel()

	const instances, early, late = 8, 2, 6

	rig := startModels(t)
	other := rig.stream(rig.modelToken(rig.claims(secondary)))
	many := newStarts(rig, instances)

	now := make(chan struct{})
	close(now)

	for instance := range instances {
		for range early {
			many.start(instance, now, 0)
		}
	}

	// Some of them are with the provider when the ends begin.
	for range instances {
		rig.provider.next(t)
	}

	var ends sync.WaitGroup

	begin := make(chan struct{})

	for instance, mine := range many.mine {
		ends.Go(func() {
			<-begin
			time.Sleep(time.Duration(instance) * 10 * time.Millisecond)
			mine.end()
		})

		for request := range late {
			many.start(instance, begin, time.Duration(request)*15*time.Millisecond)
		}
	}

	close(begin)
	ends.Wait()

	// An end that the server didn't take leaves its requests open.
	if t.Failed() {
		t.FailNow()
	}

	refused := many.check()

	rig.provider.onlyOpen(t, 1)
	other.goesOn(t)
	t.Logf("of %d requests, %d were refused and %d broke off", len(many.results), refused,
		len(many.results)-refused)
}

// One line of the log at info or above ends a model request, also one that the gateway
// refuses and answers with a trace ID. The test's server logs at debug.
func TestWorkloadAPIModelOneRecord(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	token := rig.modelToken(rig.claims(primary))
	traces := []string{"0af7651916cd43dd8448eb211c80319c", "4bf92f3577b34da6a3ce929d0e0e4736"}

	for i, message := range []io.Reader{harnessRequest(whole), strings.NewReader("junk")} {
		rig.ask(token, message, func(request *http.Request) {
			request.Header.Set("Traceparent", "00-"+traces[i]+"-b7ad6b7169203331-01")
		})
	}

	rig.cancel()
	rig.exit() // It waits for the handlers, so the log is whole.

	for _, trace := range traces {
		ends := regexp.MustCompile(`"level":"(INFO|WARN|ERROR)",` +
			`"msg":"(model request|request ended)".*"trace_id":"` + trace + `"`)
		if found := ends.FindAllString(rig.log.String(), -1); len(found) != 1 {
			t.Errorf("the model request of %s ends in %q", trace, found)
		}
	}
}

// A stop of the server waits for an open model request.
func TestWorkloadAPIModelServerStops(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	answer := rig.stream(rig.modelToken(rig.claims(primary)))

	rig.cancel()

	for deadline := time.Now().Add(startLimit); !strings.Contains(
		rig.ask("junk", harnessRequest(whole)).String(), "ServerStopping",
	); {
		if time.Now().After(deadline) {
			break // The listener may refuse new connections instead.
		}

		time.Sleep(10 * time.Millisecond)
	}

	answer.goesOn(t)
	close(answer.call.pieces)

	rest, err := io.ReadAll(answer.body)
	if err != nil || len(rest) != 0 {
		t.Errorf("the end of the answer: %q, %v", rest, err)
	}

	rig.client.CloseIdleConnections()

	if code := rig.exit(); code != 0 {
		t.Errorf("the server ended with %d: %s", code, rig.log)
	}
}

func TestWorkloadAPIModelRefusesOldHeadersWithoutToken(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	mine := rig.claims(primary)
	calls, asked := rig.provider.calls.Load(), rig.store.asked.Load()

	oldHeaders := func(request *http.Request) {
		request.Header.Set("Content-Type", "message/http")
		request.Header.Set("X-Forwarded-Host", "llm.afakt.internal")
		request.Header.Set("Afakt-Workload-Id", mine.workload)
		request.Header.Set("Afakt-Profile", primary)
	}

	got := rig.ask("", harnessRequest(whole), oldHeaders)
	if !got.is(http.StatusUnauthorized, tokenInvalid) {
		t.Errorf("workload API: %s", got)
	}

	if callerstest.Named {
		for _, path := range []string{filepath.Join(rig.dir, linkSocketFile), rig.apiSocket()} {
			request, err := http.NewRequestWithContext(
				t.Context(), http.MethodPost, testAPI+modelPath, harnessRequest(whole),
			)
			if err != nil || request == nil {
				t.Fatal(err)

				return
			}

			oldHeaders(request)

			got := rig.do(unixClient(path), request)
			if got.status != http.StatusNotFound {
				t.Errorf("%s: %s %s", filepath.Base(path), got, got.body)
			}
		}
	}

	if now := rig.provider.calls.Load(); now != calls {
		t.Errorf("%d requests reached the provider", now-calls)
	}

	if now := rig.store.asked.Load(); now != asked {
		t.Errorf("the gateway asked the secret store %d times", now-asked)
	}
}
