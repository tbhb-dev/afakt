// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Model requests on the workload API of a running server: an ordinary day, and what
// must never happen. Their names start with TestWorkloadAPI, so that CI's jobs for
// macOS and Windows run them.

package main

import (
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
	mine := rig.claims(primary)
	good := rig.modelToken(mine)
	ofTheAPI := mine.token()

	ended := rig.claims(primary)
	ofEnded := rig.modelToken(ended)
	ended.end()

	superseded := rig.claims(primary)
	ofSuperseded := rig.modelToken(superseded)
	startNewer(t, superseded)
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
	plain := rig.claims("")
	claims := claimsOf(t, plain.token())
	claims["aud"] = claimsOf(t, good)["aud"]
	delete(claims, vouchedClaim)
	withoutProfile := rig.signed(good, claims)

	certified := rig.showing(rig.member.token.bundle, rig.member.certificate, new(int))
	calls, asked := rig.provider.calls.Load(), rig.store.asked.Load()

	for name, test := range map[string]struct {
		token, code string
		status      int
		change      func(*http.Request)
	}{
		"a token for the workload API": {ofTheAPI, "token-invalid", 401, nil},
		"no token":                     {"", "token-invalid", 401, nil},
		"text":                         {"junk", "token-invalid", 401, nil},
		"two tokens": {good, "token-invalid", 401, func(request *http.Request) {
			request.Header.Add("Authorization", "Bearer "+good)
		}},
		"an ended instance":        {ofEnded, "instance-not-current", 403, nil},
		"a superseded instance":    {ofSuperseded, "instance-not-current", 403, nil},
		"a removed worker":         {ofRemoved, "instance-not-current", 403, nil},
		"an instance without one":  {withoutProfile, "profile-missing", 403, nil},
	} {
		change := test.change
		if change == nil {
			change = func(*http.Request) {}
		}

		got := rig.ask(test.token, harnessRequest(whole), change)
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

	if !got.is(http.StatusUnauthorized, "token-invalid") {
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

// Never: a request that outlives its instance, wherever it is. Another instance's
// request goes on.
func TestWorkloadAPIModelEndsWithItsInstance(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	other := rig.stream(rig.modelToken(rig.claims(secondary)))

	broken := func(name string, done <-chan modelAnswer) {
		t.Helper()

		got := answered(t, done, cutLimit)
		if got.broke == nil {
			t.Errorf("%s: a clean end: %s", name, got)
		}

		other.goesOn(t)
	}

	// The first of the profile, so that the gateway doesn't have its secret yet.
	mine := rig.claims(primary)
	hold := make(chan struct{})
	rig.store.hold.Store(&hold)

	calls := rig.provider.calls.Load()
	done := rig.later(rig.modelToken(mine), harnessRequest("stream"))
	<-rig.store.waiting
	mine.end()
	broken("while it waits for a secret", done)
	rig.store.hold.Store(nil)
	close(hold)

	mine = rig.claims(primary)
	body, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })

	asked := rig.store.asked.Load()
	done = rig.later(rig.modelToken(mine), body)

	_, err := io.WriteString(writer, harnessHead(100)+"half")
	if err != nil {
		t.Fatal(err)
	}

	// The gateway looks the profile up after the head, and then reads the body.
	for deadline := time.Now().Add(startLimit); rig.store.asked.Load() == asked; {
		if time.Now().After(deadline) {
			t.Fatal("the gateway didn't read the head")
		}

		time.Sleep(time.Millisecond)
	}

	mine.end()
	broken("while its body arrives", done)

	if now := rig.provider.calls.Load(); now != calls {
		t.Errorf("%d requests reached the provider", now-calls)
	}

	mine = rig.claims(primary)
	done = rig.later(rig.modelToken(mine), harnessRequest("stream"))
	call := rig.provider.next(t)
	mine.end()
	broken("before the first byte", done)
	closedWithin(t, call)

	for name, end := range map[string]func(claimed){
		"in the middle of the answer": claimed.end,
		"when somebody removes the worker": claimed.forceRemoval,
	} {
		mine = rig.claims(primary)
		running := rig.stream(rig.modelToken(mine))
		end(mine)

		rest := make(chan modelAnswer, 1)

		go func() {
			text, err := io.ReadAll(running.body)
			rest <- modelAnswer{status: 200, header: nil, body: string(text), broke: err}
		}()

		broken(name, rest)
		closedWithin(t, running.call)
	}

	rig.checkNothingRecorded()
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

	var (
		mine   [instances]claimed
		tokens [instances]string
	)

	for i := range mine {
		mine[i] = rig.claims(primary)
		tokens[i] = rig.modelToken(mine[i])
	}

	rig.linkClient() // Its stand-in starts once, and not in two goroutines.

	var (
		begin   = make(chan struct{})
		ends    sync.WaitGroup
		results []<-chan modelAnswer
	)

	start := func(instance int, after <-chan struct{}, delay time.Duration) {
		done := make(chan modelAnswer, 1)
		results = append(results, done)

		go func() {
			<-after
			time.Sleep(delay)
			done <- read(rig.send(tokens[instance], harnessRequest("stream")))
		}()
	}

	now := make(chan struct{})
	close(now)

	for i := range instances {
		for range early {
			start(i, now, 0)
		}
	}

	// Some of them are with the provider when the ends begin.
	for range instances {
		rig.provider.next(t)
	}

	for i := range instances {
		ends.Go(func() {
			<-begin
			time.Sleep(time.Duration(i) * 10 * time.Millisecond)
			mine[i].end()
		})

		for j := range late {
			start(i, begin, time.Duration(j)*15*time.Millisecond)
		}
	}

	close(begin)
	ends.Wait()

	refused := 0

	for _, done := range results {
		got := answered(t, done, cutLimit)

		switch {
		case got.is(http.StatusForbidden, "instance-not-current"):
			refused++
		case got.broke == nil:
			t.Errorf("a request of an ended instance: %s", got)
		}
	}

	for deadline := time.Now().Add(cutLimit); rig.provider.open.Load() != 1; {
		if time.Now().After(deadline) {
			t.Fatalf("%d connections to the provider are open", rig.provider.open.Load())
		}

		time.Sleep(time.Millisecond)
	}

	other.goesOn(t)
	t.Logf("of %d requests, %d were refused and %d broke off", len(results), refused,
		len(results)-refused)
}

// Never: an agent that breaks off for no reason. An answer outlasts its token and a
// request to stop, by 20 minutes of the server's clock, and arrives complete. So does
// an upload over the listener's limit of 64 KiB and its time limits.
func TestWorkloadAPIModelLongAnswer(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	mine := rig.claims(primary)
	good := rig.modelToken(mine)

	// A token of 5 minutes of which some seconds are left, with the minute of
	// difference between clocks that the check allows.
	claims := claimsOf(t, good)
	expiry := time.Now().Add(-53 * time.Second).Unix()
	claims["exp"], claims["iat"] = expiry, expiry-300
	short := rig.signed(good, claims)

	answer := rig.stream(short)

	upload, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })

	long := strings.Repeat("a", 1<<20)
	slow := rig.later(short, upload)

	_, err := io.WriteString(writer, harnessHead(len(long))+long[:len(long)/2])
	if err != nil {
		t.Fatal(err)
	}

	got := rig.adminWith(http.MethodPost,
		workloadsPath+"/"+mine.workload+"/instances/"+mine.instance+"/stop", nil)
	if got.status != http.StatusOK {
		t.Fatalf("stop: %s %s", got, got.body)
	}

	rig.clock.set(20 * time.Minute)

	// The token runs out, so a new request with it fails.
	for deadline := time.Now().Add(startLimit); ; time.Sleep(200 * time.Millisecond) {
		refused := rig.ask(short, harnessRequest(whole))
		if refused.is(http.StatusUnauthorized, "token-invalid") {
			break
		}

		if refused.body != wholeAnswer || time.Now().After(deadline) {
			t.Fatalf("a token that runs out: %s", refused)
		}

		rig.provider.next(t)
	}

	_, err = io.WriteString(writer, long[len(long)/2:])
	if err == nil {
		err = writer.Close()
	}

	if err != nil {
		t.Fatal(err)
	}

	uploaded := rig.provider.next(t)
	if uploaded.body != long {
		t.Errorf("the provider got %d bytes", len(uploaded.body))
	}

	uploaded.pieces <- "data: uploaded\n"
	close(uploaded.pieces)

	if got := answered(t, slow, startLimit); got.broke != nil || got.body != "data: uploaded\n" {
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
			writer.Header()["afakt-llm-gateway-error"] = []string{"token-invalid"}
			writer.Header().Add(gatewayCode, "instance-not-current")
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
	if !ours.is(http.StatusUnauthorized, "token-invalid") ||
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
		rig.ask("junk", harnessRequest(whole)).String(), "ServerStopping"); {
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

	client, base := unixClient(filepath.Join(server.dir, linkSocketFile)), "http://unix"
	if !server.namesCallers() {
		client, base = tcpClient(), server.serveOnLoopback("link-stand-in", server.linkMux)
	}

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, base+modelPath, harnessRequest(whole),
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", "llm.afakt.internal")
	request.Header.Set("Afakt-Workload-Id", "workload-1")
	request.Header.Set("Afakt-Profile", primary)

	got := server.do(client, request)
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
