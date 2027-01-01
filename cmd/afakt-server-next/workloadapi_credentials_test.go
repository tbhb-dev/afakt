// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The credentials of a workload go to its own instance's token, and to nothing else.

package main

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// Made-up values of two stored secrets.
const (
	valueOfOne = "ghp_made_up_value_of_the_first_workload"
	valueOfTwo = "ghp_made_up_value_of_the_other_workload"
)

// credential is a workload with one credential from the secret of this name, whose
// value the server has.
func (s *testServer) credential(name, value string) workloads.Workload {
	s.t.Helper()

	var none workloads.Workload

	api, err := sdk.New(workloadSocket(s.apiSocket()))
	if err != nil || api == nil {
		s.t.Fatal(err)

		return none // For the nil analyzer.
	}

	request, err := http.NewRequestWithContext(s.t.Context(), http.MethodPost,
		api.URL()+"/fixture/github-token?name="+name, strings.NewReader(value))
	if err != nil {
		s.t.Fatal(err)
	}

	response, err := api.Do(request)
	if err != nil || response == nil || response.StatusCode != http.StatusCreated {
		s.t.Fatal("store a made-up token", err)

		return none
	}

	_ = response.Body.Close()

	return s.createWith("", []workloads.WorkloadCredential{{
		Name: name,
		GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
			SecretName: name,
		},
		Placeholder: nil,
	}})
}

// withCredentials starts a server with two workloads, each with a credential of its
// own, that two workers have claimed.
func withCredentials(t *testing.T) (*testServer, claimed, claimed) {
	t.Helper()

	server := newTestServer(t)
	server.fixtures = storedTokens
	server.start(server.workerAPIArgs()...)

	// A worker holds one instance at a time.
	one := server.newHolder("studio").takes(server.credential("first", valueOfOne))
	two := server.newHolder("other").takes(server.credential("second", valueOfTwo))

	return server, one, two
}

// Never: credentials for somebody else. Neither of two tokens gets the other's, a
// worker's certificate alone gets nothing, and neither does the old address with a
// worker's ID.
func TestWorkloadAPICredentialsOnlyOwn(t *testing.T) {
	t.Parallel()

	server, one, two := withCredentials(t)
	bundle := one.holder.token.bundle
	client := server.supervisor(bundle)
	tokens := map[string]string{one.instance: one.token(), two.instance: two.token()}
	missing := "workload_instance_01kc000000e00800000000000f"

	for _, row := range []struct {
		mine, other      claimed
		value, elsewhere string
	}{
		{one, two, valueOfOne, valueOfTwo},
		{two, one, valueOfTwo, valueOfOne},
	} {
		authorization := "Bearer " + tokens[row.mine.instance]

		got := server.credentials(client, row.mine.instance, authorization)
		if got.status != http.StatusOK || got.header.Get("Cache-Control") != noStore ||
			!strings.Contains(string(got.body), row.value) ||
			strings.Contains(string(got.body), row.elsewhere) {
			t.Errorf("its own: %s", got)
		}

		other := server.credentials(client, row.other.instance, authorization)
		none := server.credentials(client, missing, authorization)

		if !other.is(http.StatusNotFound, notFound) || !sameButForTheTrace(other, none) {
			t.Errorf("another instance: %s %s, a missing one: %s", other, other.body, none.body)
		}
	}

	checkOnlyATokenCounts(t, server, one, two)

	// Nothing of the two values is in a log or a record.
	for _, value := range []string{valueOfOne, valueOfTwo} {
		if strings.Contains(server.log.String(), value) {
			t.Error("a credential is in the server's log")
		}
	}
}

// checkOnlyATokenCounts asks without the token of an instance: with a worker's
// certificate, with the old address, and with a token for another service.
func checkOnlyATokenCounts(t *testing.T, server *testServer, one, two claimed) {
	t.Helper()

	bundle := one.holder.token.bundle
	requested := 0
	certified := server.showing(bundle, one.holder.certificate, &requested)
	old := instancePath(one.instance, "credentials") + "?id=" + one.holder.id +
		"&run=1&reservation=" + strconv.Itoa(one.reservation)

	for _, path := range []string{instancePath(one.instance, "credentials"), old} {
		for name, client := range map[string]*http.Client{
			"a worker's certificate": certified, "nothing": server.supervisor(bundle),
		} {
			got, err := server.call(client, http.MethodGet, path, nil)
			if err != nil || !got.is(http.StatusUnauthorized, "InvalidToken") ||
				strings.Contains(string(got.body), valueOfOne) {
				t.Errorf("%s with %s: %s %v", path, name, got, err)
			}
		}
	}

	if requested != 0 {
		t.Errorf("the workload API asked %d times for a certificate", requested)
	}

	// The worker's own API has no such route.
	got := server.must(one.holder.held(), http.MethodGet,
		instancePath(one.instance, "credentials"), nil)
	if got.status != http.StatusNotFound {
		t.Errorf("on the worker API: %s", got)
	}

	// The token of an instance that has a model account, for its models, is for
	// another service.
	third := server.newHolder("third").claims("claude-code:primary")
	models := newToken(t, server.renew(server.supervisor(bundle), third.token(), forModels))

	got = server.credentials(server.supervisor(bundle), third.instance, "Bearer "+models)
	if !got.is(http.StatusUnauthorized, "InvalidToken") {
		t.Errorf("with a token for models: %s", got)
	}

	checkAStopEndsIt(t, server, one, two)
}

// checkAStopEndsIt stops the first instance, which then gets nothing anymore, while
// the other one goes on.
func checkAStopEndsIt(t *testing.T, server *testServer, one, two claimed) {
	t.Helper()

	bundle := one.holder.token.bundle

	server.execute("workloads", `UPDATE workload_instances
		SET stop_requested_at=claimed_at, stop_reason='user-request' WHERE id='`+one.instance+`'`)

	for _, row := range []struct {
		of   claimed
		want int
	}{{one, http.StatusConflict}, {two, http.StatusOK}} {
		got := server.credentials(
			server.supervisor(bundle), row.of.instance, "Bearer "+row.of.token(),
		)
		if got.status != row.want {
			t.Errorf("%s after the stop of one: %s %s", row.of.instance, got, got.body)
		}
	}
}

// Never: a workload that ends without a reason. A token from before a restart of the
// server gets the credentials after it, so a supervisor only has to ask again.
func TestWorkloadAPITokenSurvivesARestart(t *testing.T) {
	t.Parallel()

	server, one, _ := withCredentials(t)
	authorization := "Bearer " + one.token()

	server.restart()

	got := server.credentials(
		server.supervisor(one.holder.token.bundle),
		one.instance,
		authorization,
	)
	if got.status != http.StatusOK || !strings.Contains(string(got.body), valueOfOne) {
		t.Errorf("after a restart: %s", got)
	}
}
