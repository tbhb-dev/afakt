// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Model requests on the workload API of a running server: an ordinary day, and what
// must never happen. Their names start with TestWorkloadAPI, so that CI's jobs for
// macOS and Windows run them.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/sdk/go/worker"
)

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

	if got := rig.ask(good, harnessRequest(whole)); got.body != wholeAnswer {
		t.Errorf("the good token: %s", got)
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
	release := sync.OnceFunc(func() {
		r.store.hold.Store(nil)
		close(hold)
	})

	// Also a test that fails before the release leaves no request waiting.
	r.t.Cleanup(release)
	r.store.hold.Store(&hold)

	calls := r.provider.calls.Load()
	done := r.later(r.modelToken(mine), harnessRequest("stream"))

	select {
	case <-r.store.waiting:
	case got := <-done:
		r.t.Fatalf("the request ended before it waited for a secret: %s", got)
	case <-time.After(startLimit):
		r.t.Fatalf("no request waited for a secret within %s", startLimit)
	}

	mine.end()
	r.broken("while it waits for a secret", done)
	release()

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

// confirmEnd is [claimed.end] for a goroutine that isn't the test's own, which can't
// stop the test. The test's goroutine makes client, the one of the worker.
func confirmEnd(ctx context.Context, client *worker.ClientWithResponses, mine claimed) error {
	at := time.Now().UTC().Format(time.RFC3339)
	stream := worker.InstanceStreamResult{Size: 0, Missing: false}
	result := worker.InstanceResult{
		ExitCode: new(0), StartedAt: &at, FinishedAt: &at, Reason: nil,
		Stdout: stream, Stderr: stream,
	}

	got, err := client.ConfirmInstanceEndWithResponse(ctx, mine.instance,
		worker.InstanceEndReport{
			Run: mine.holder.run, Reservation: mine.reservation, Result: result,
			CreationMarker: true,
		})
	if err != nil {
		return fmt.Errorf("end %s: %w", mine.instance, err)
	}

	if got.JSON200 == nil {
		return fmt.Errorf("%w %s: %s %s", errNoEnd, mine.instance, got.Status(), got.Body)
	}

	return nil
}

var errNoEnd = errors.New("the server didn't confirm the end of")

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
	failed := make([]error, instances)

	for instance, mine := range many.mine {
		client := mine.holder.wire()

		ends.Go(func() {
			<-begin
			time.Sleep(time.Duration(instance) * 10 * time.Millisecond)

			failed[instance] = confirmEnd(t.Context(), client, mine)
		})

		for request := range late {
			many.start(instance, begin, time.Duration(request)*15*time.Millisecond)
		}
	}

	close(begin)
	ends.Wait()

	err := errors.Join(failed...)
	if err != nil {
		t.Fatal(err)
	}

	refused := many.check()

	rig.provider.onlyOpen(t, 1)
	other.goesOn(t)
	t.Logf("of %d requests, %d were refused and %d broke off", len(many.results), refused,
		len(many.results)-refused)
}

// almostRunOut is a token of 5 minutes of which some seconds are left, with the
// minute of difference between clocks that the check allows.
func (r *modelRig) almostRunOut(good string) string {
	r.t.Helper()

	claims := claimsOf(r.t, good)
	expiry := time.Now().Add(-30 * time.Second).Unix()
	claims["exp"], claims["iat"] = expiry, expiry-300

	return r.signed(good, claims)
}

// runsOut waits until the server refuses a new request with token.
func (r *modelRig) runsOut(token string) {
	r.t.Helper()

	for deadline := time.Now().Add(startLimit); ; time.Sleep(200 * time.Millisecond) {
		got := r.ask(token, harnessRequest(whole))
		if got.is(http.StatusUnauthorized, tokenInvalid) {
			return
		}

		if got.body != wholeAnswer || time.Now().After(deadline) {
			r.t.Fatalf("a token that runs out: %s", got)
		}

		r.provider.next(r.t)
	}
}

// upload is a request whose body is on its way.
type upload struct {
	writer *io.PipeWriter
	rest   string
	done   <-chan modelAnswer
}

// upload sends the head and the first half of a request.
func (r *modelRig) upload(token, body string) upload {
	r.t.Helper()

	source, writer := io.Pipe()

	r.t.Cleanup(func() { _ = writer.Close() })

	done := r.later(token, source)

	_, err := io.WriteString(writer, harnessHead(len(body))+body[:len(body)/2])
	if err != nil {
		r.t.Fatal(err)
	}

	return upload{writer: writer, rest: body[len(body)/2:], done: done}
}

func (u upload) finish(t *testing.T) {
	t.Helper()

	_, err := io.WriteString(u.writer, u.rest)

	err = errors.Join(err, u.writer.Close())
	if err != nil {
		t.Fatal(err)
	}
}

// Never: an agent that breaks off for no reason. An answer outlasts its token and a
// request to stop, by 20 minutes of the server's clock, and arrives complete. So does
// an upload over the listener's limit of 64 KiB and its time limits.
func TestWorkloadAPIModelLongAnswer(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	mine := rig.claims(primary)
	short := rig.almostRunOut(rig.modelToken(mine))
	answer := rig.stream(short)

	long := strings.Repeat("a", 1<<20)
	slow := rig.upload(short, long)

	stopped := rig.adminWith(http.MethodPost,
		workloadsPath+"/"+mine.workload+"/instances/"+mine.instance+"/stop", nil)
	if stopped.status != http.StatusOK {
		t.Fatalf("stop: %s %s", stopped, stopped.body)
	}

	rig.clock.set(20 * time.Minute)
	rig.runsOut(short)
	slow.finish(t)

	uploaded := rig.provider.next(t)
	if uploaded.body != long {
		t.Errorf("the provider got %d bytes", len(uploaded.body))
	}

	uploaded.pieces <- "data: uploaded\n"

	close(uploaded.pieces)

	if got := answered(t, slow.done, startLimit); got.broke != nil ||
		got.body != "data: uploaded\n" {
		t.Errorf("the slow upload: %s", got)
	}

	answer.call.pieces <- "data: last\n"

	close(answer.call.pieces)

	rest, err := io.ReadAll(answer.body)
	if err != nil || string(rest) != "data: last\n" {
		t.Errorf("the end of the long answer: %q, %v", rest, err)
	}

	rig.checkNothingRecorded()
}

// Never: a provider's refusal that looks like the server's, or the other way round.
// The provider sends the server's header by itself.
func TestWorkloadAPIModelWhoRefused(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	token := rig.modelToken(rig.claims(primary))

	for _, status := range []int{200, 401, 403, 500} {
		lookalike := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			// As the provider writes it, and not in Go's form of the name.
			writer.Header()["afakt-llm-gateway-error"] = []string{tokenInvalid}
			writer.Header().Add(gatewayCode, otherInstance)
			writer.Header().Set("Request-Id", "req_made_up")
			writer.WriteHeader(status)
			_, _ = io.WriteString(writer, "the provider's own words")
		})
		rig.provider.instead.Store(&lookalike)

		got := rig.ask(token, harnessRequest(whole))
		if got.broke != nil || got.status != status || got.body != "the provider's own words" ||
			got.header.Get("Request-Id") != "req_made_up" ||
			len(got.header.Values(gatewayCode)) != 0 {
			t.Errorf("the provider's %d: %s %v", status, got, got.header)
		}
	}

	ours := rig.ask("junk", harnessRequest(whole))
	if !ours.is(http.StatusUnauthorized, tokenInvalid) ||
		!strings.Contains(ours.body, `"authentication_error"`) {
		t.Errorf("the server's 401: %s", ours)
	}

	rig.checkNothingRecorded()
}

// Never: a secret in a record, also when something fails.
func TestWorkloadAPIModelNoSecretInARecord(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	mine := rig.claims(primary)
	token := rig.modelToken(mine)

	ask := func(token string, message io.Reader) {
		t.Helper()
		rig.ask(token, message)
	}

	ask(token, harnessRequest(whole))
	ask(token+"x", harnessRequest(whole))
	ask(token, strings.NewReader("no request "+token))
	ask(token, harnessRequest(whole, "Content-Length: 1"))

	echo := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
	})
	rig.provider.instead.Store(&echo)
	ask(token, harnessRequest(whole))

	// The provider goes away.
	rig.provider.server.Close()
	ask(token, harnessRequest(whole))

	rig.execute("workloads", "ALTER TABLE workload_instances RENAME TO workload_instances_gone")

	failed := rig.ask(token, harnessRequest(whole))
	if failed.status != http.StatusServiceUnavailable {
		t.Errorf("without the database: %s", failed)
	}

	rig.execute("workloads", "ALTER TABLE workload_instances_gone RENAME TO workload_instances")
	mine.end()
	ask(token, harnessRequest(whole))

	rig.checkNothingRecorded()
}

// A stop of the server waits for an open model request, as on link.sock.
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

// Without the address of the workload API, the server and link.sock work as before.
func TestWorkloadAPIModelWithoutTheAPI(t *testing.T) {
	t.Parallel()

	server, provider, _ := newModelServer(t)
	server.start("--secrets-key-file=" + server.key)
	server.profile("primary", signInOne)

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, testAPI+modelPath, harnessRequest(whole),
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", "llm.afakt.internal")
	request.Header.Set("Afakt-Workload-Id", "workload-1")
	request.Header.Set("Afakt-Profile", primary)

	got := server.do(unixClient(filepath.Join(server.dir, linkSocketFile)), request)
	if got.status != http.StatusOK || string(got.body) != wholeAnswer {
		t.Fatalf("on link.sock: %s %s", got, got.body)
	}

	if call := provider.next(t); call.authorization != "Bearer "+signInOne {
		t.Errorf("the provider got %q", call.authorization)
	}

	if strings.Contains(server.log.String(), workloadAPIListener) {
		t.Error("the server opened a workload API")
	}
}
