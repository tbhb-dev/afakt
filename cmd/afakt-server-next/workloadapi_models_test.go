// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Model requests on the workload API of a running server: an ordinary day, and what
// must never happen. Their names start with TestWorkloadAPI, so that CI's jobs for
// macOS and Windows run them.

package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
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

func requestWithOldHeaders(t *testing.T, target string) *http.Request {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, target, harnessRequest(whole),
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return nil
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", "llm.afakt.internal")
	request.Header.Set("Afakt-Workload-Id", "workload-1")
	request.Header.Set("Afakt-Profile", primary)

	return request
}

// Never: a caller that the server believes without a proof. A request with the old
// headers and no token gets a refusal on every listener, and the server creates no
// extra Unix socket in its data folder.
func TestWorkloadAPIModelNeverWithoutAProof(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	assertOnlyAPISocket(t, rig.dir)
	calls, asked := rig.provider.calls.Load(), rig.store.asked.Load()

	// Workload API: refused with 401 token-invalid.
	got := rig.do(rig.client, requestWithOldHeaders(t, rig.workloads+modelPath))
	if got.status != http.StatusUnauthorized || got.header.Get(gatewayCode) != tokenInvalid {
		t.Errorf("workload API without token: %d %q %s",
			got.status, got.header.Get(gatewayCode), got.body)
	}

	// Worker API: refused as 404 both for a joined worker and for an unauthenticated caller.
	for name, client := range map[string]*http.Client{
		"worker API (joined)":   rig.member.held(),
		"worker API (stranger)": rig.client,
	} {
		got = rig.do(client, requestWithOldHeaders(t, rig.address+modelPath))
		if got.status != http.StatusNotFound {
			t.Errorf("%s: %s %s, want 404", name, got, got.body)
		}
	}

	checkLocalListenersRefuseModelHeaders(t, rig.testServer)

	if now := rig.provider.calls.Load(); now != calls {
		t.Errorf("%d requests reached the provider", now-calls)
	}

	if now := rig.store.asked.Load(); now != asked {
		t.Errorf("the gateway asked the secret store %d times", now-asked)
	}

	checkPlainServerRefusesModelHeaders(t)
}

func checkLocalListenersRefuseModelHeaders(t *testing.T, server *testServer) {
	t.Helper()

	got := server.do(tcpClient(), requestWithOldHeaders(t, server.health+modelPath))
	if got.status != http.StatusForbidden {
		t.Errorf("health listener: %s %s, want 403", got, got.body)
	}

	if callerstest.Named {
		got = server.do(
			unixClient(server.apiSocket()), requestWithOldHeaders(t, testAPI+modelPath),
		)
		if got.status != http.StatusNotFound {
			t.Errorf("API socket: %s %s, want 404", got, got.body)
		}
	}
}

func checkPlainServerRefusesModelHeaders(t *testing.T) {
	t.Helper()

	// Without remote API origins, the server opens no workload API and no extra Unix socket.
	plain, plainProvider, plainStore := newModelServer(t)
	plain.start("--secrets-key-file=" + plain.key)
	plain.profile("primary", signInOne)
	assertOnlyAPISocket(t, plain.dir)

	plainCalls, plainAsked := plainProvider.calls.Load(), plainStore.asked.Load()

	checkLocalListenersRefuseModelHeaders(t, plain)

	if plainProvider.calls.Load() != plainCalls || plainStore.asked.Load() != plainAsked {
		t.Errorf("plain server reached provider=%d store=%d",
			plainProvider.calls.Load()-plainCalls, plainStore.asked.Load()-plainAsked)
	}

	if strings.Contains(plain.log.String(), workloadAPIListener) {
		t.Error("the server opened a workload API")
	}
}
