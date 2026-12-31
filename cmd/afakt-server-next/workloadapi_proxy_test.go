// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"
)

// Never: an agent that breaks off for no reason. An answer streams for 20 minutes of the clocks, while each token
// lasts 5, and arrives whole. New requests work all along. The server's check of a token reads the computer's clock,
// so the token that the answer began with has a few seconds left on the server.
func TestWorkloadAPIProxyAnswerOutlastsItsTokens(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	proxy := rig.proxy()
	short := rig.almostRunOut(proxy.token)
	proxy.give(short)

	answer := proxy.stream(t.Context())

	const step = 4 * time.Minute

	// By the proxy's clock, each token runs out in the step after it came.
	for range 5 {
		proxy.clock.Advance(step)
		proxy.renew()
		answer.goesOn(t)
		proxy.answers()
	}

	rig.clock.set(5 * step)
	rig.runsOut(short)
	proxy.answers()
	answer.goesOn(t)
	close(answer.call.pieces)

	rest, err := io.ReadAll(answer.body)
	if err != nil || len(rest) != 0 {
		t.Errorf("the end of the long answer: %q, %v", rest, err)
	}

	proxy.checkNoToken()
}

// Never: one agent that ends the others. Of three open answers, one agent hangs up, the provider breaks one off with an
// error and refuses a new request, and the third one's answer arrives whole.
func TestWorkloadAPIProxyOneAgentAloneEnds(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	proxy := rig.proxy()

	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()

	leaving := proxy.stream(ctx)
	failing := proxy.stream(t.Context())
	staying := proxy.stream(t.Context())

	hangUp()

	select {
	case <-leaving.call.closed:
	case <-time.After(startLimit):
		t.Fatal("the provider's connection is still open after its agent hung up")
	}

	failing.call.pieces <- abort

	rest, err := io.ReadAll(failing.body)
	if err == nil {
		t.Errorf("a broken answer looks whole: %q", rest)
	}

	overloaded := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(writer, "overloaded")
	})
	rig.provider.instead.Store(&overloaded)

	if got := proxy.ask(); got.status != http.StatusServiceUnavailable || got.body != "overloaded" {
		t.Errorf("the provider's error: %s", got)
	}

	rig.provider.instead.Store(nil)
	staying.goesOn(t)
	close(staying.call.pieces)

	rest, err = io.ReadAll(staying.body)
	if err != nil || len(rest) != 0 {
		t.Errorf("the end of the third answer: %q, %v", rest, err)
	}

	proxy.checkNoToken()
}

// Never: a request after a restart that never works again. The server restarts 20 times, between requests and during
// one. An open answer breaks off visibly, and the next request works without a new workload.
func TestWorkloadAPIProxyRestarts(t *testing.T) {
	t.Parallel()

	rig := startModels(t, outsideTemporal(t)...)
	proxy := rig.proxy()

	for restart := range 20 {
		if restart%2 == 0 {
			proxy.restart()
		} else {
			open := proxy.stream(t.Context())

			proxy.restart()

			rest, err := io.ReadAll(open.body)
			if err == nil {
				t.Fatalf("restart %d: the open answer looks whole: %q", restart, rest)
			}
		}

		proxy.answers()
	}

	proxy.checkNoToken()
}

// Never: a provider's 401 that the proxy takes for its own, or the server's own 401 that reaches a program as if it
// were a provider's. A problem with the LLM profile is a 403, which needs no new token.
func TestWorkloadAPIProxyWhoRefused(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	proxy := rig.proxy()

	proxy.passesOn401()
	rig.removeProfile()

	if got := proxy.ask(); !got.is(http.StatusForbidden, "profile-not-found") || proxy.refused() {
		t.Errorf("without the profile: %s", got)
	}

	// The server takes the supervisor's token on no route for models.
	proxy.give(proxy.own)

	got := proxy.ask()
	away := got.is(http.StatusServiceUnavailable, "server-unavailable") &&
		got.header.Get("Retry-After") == "5"

	if !away || !proxy.refused() {
		t.Errorf("the server's 401: %s %v", got, got.header)
	}

	proxy.renew()

	if got := proxy.ask(); !got.is(http.StatusForbidden, "profile-not-found") {
		t.Errorf("with a new token: %s", got)
	}

	proxy.checkNoToken()
}

// passesOn401 expects a provider's 401 to reach the program as it is, also one that's marked as the server marks its
// own, and to cost no token.
func (p *workloadProxy) passesOn401() {
	t := p.rig.t
	t.Helper()

	refusing := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set(gatewayCode, tokenInvalid)
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(writer, "bad key")
	})
	p.rig.provider.instead.Store(&refusing)

	defer p.rig.provider.instead.Store(nil)

	got := p.ask()
	marked := got.header.Get(gatewayCode) != ""

	if got.status != http.StatusUnauthorized || got.body != "bad key" || marked || p.refused() {
		t.Errorf("the provider's 401: %s", got)
	}
}

// removeProfile deletes the primary LLM profile.
func (r *modelRig) removeProfile() {
	r.t.Helper()

	const profile = "/api/v1/models/llm-profiles/" + primary

	tag := r.adminWith(http.MethodGet, profile, nil).header.Get("ETag")

	gone := r.adminWith(http.MethodDelete, profile, nil, "If-Match", tag)
	if gone.status != http.StatusNoContent {
		r.t.Fatalf("delete the profile: %s %s", gone, gone.body)
	}
}

// Never: a sign-in that a program chooses. Whatever it sends, the provider gets the sign-in of its own workload's
// profile or none of the server's, or the proxy refuses.
func TestWorkloadAPIProxyNoChosenSignIn(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	proxy := rig.proxy()
	other := rig.claims(secondary)

	const own = "Bearer a-credential-of-the-program"

	old := func(request *http.Request) {
		request.Header.Set("Afakt-Workload-Id", other.workload)
		request.Header.Set("Afakt-Profile", secondary)
		request.Header.Set("X-Forwarded-Host", "api.openai.com")
	}
	ownToo := func(request *http.Request) {
		old(request)
		request.Header.Set("Authorization", own)
	}

	for want, change := range map[string]func(*http.Request){"Bearer " + signInOne: old, own: ownToo} {
		got := proxy.ask(change)
		if got.status != http.StatusOK || got.body != wholeAnswer {
			t.Fatalf("with old headers: %s", got)
		}

		if call := rig.provider.next(t); call.authorization != want {
			t.Errorf("the provider got %q, want %q", call.authorization, want)
		}
	}

	calls := rig.provider.calls.Load()

	for name, change := range map[string]func(*http.Request){
		"another name":   func(request *http.Request) { request.Host = "api.anthropic.com" },
		"another target": func(request *http.Request) { request.URL.Opaque = "//api.anthropic.com/v1/messages" },
	} {
		got := proxy.ask(change)
		if got.status != http.StatusBadRequest || got.header.Get(gatewayCode) == "" ||
			rig.provider.calls.Load() != calls {
			t.Errorf("%s: %s", name, got)
		}
	}

	proxy.checkNoToken()
}
