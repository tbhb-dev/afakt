// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sdk_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// heard records the Afakt-Agent headers of the requests of a server.
func heard(t *testing.T, answer http.HandlerFunc) (string, chan []string) {
	t.Helper()

	got := make(chan []string, 10)

	record := func(writer http.ResponseWriter, request *http.Request) {
		got <- request.Header.Values("Afakt-Agent")

		answer(writer, request)
	}

	server := httptest.NewServer(http.HandlerFunc(record))
	t.Cleanup(server.Close)

	return server.URL, got
}

// withAgent is the configuration of a client that says this about its agent.
func withAgent(address, agent string) sdk.Config {
	return sdk.Config{
		Address: address, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0, Agent: agent,
	}
}

// sendAsAgent sends a request of method to the client's server, and returns the request.
func sendAsAgent(t *testing.T, config sdk.Config, method string) *http.Request {
	t.Helper()

	client, err := sdk.New(config)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request, failed := http.NewRequestWithContext(t.Context(), method, client.URL(),
		strings.NewReader(""))
	if failed != nil {
		panic(failed) // As above.
	}

	response, failed := client.Do(request)
	if failed == nil {
		failed = response.Body.Close()
	}

	if failed != nil {
		t.Log(failed) // A redirect is an error of the client.
	}

	return request
}

func TestAgentHeader(t *testing.T) {
	t.Parallel()

	const agent = "harness=codex;session=s"

	address, got := heard(t, func(http.ResponseWriter, *http.Request) {})

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		request := sendAsAgent(t, withAgent(address, agent), method)

		if sent := <-got; !slices.Equal(sent, []string{agent}) {
			t.Errorf("%s sends %q", method, sent)
		}

		if request.Header.Get("Afakt-Agent") != "" {
			t.Errorf("%s changes the caller's headers", method)
		}

		sendAsAgent(t, withAgent(address, ""), method)

		if sent := <-got; len(sent) != 0 {
			t.Errorf("%s without an agent sends %q", method, sent)
		}
	}
}

// The header goes to afakt's server only, and no redirect takes it anywhere else.
func TestAgentHeaderStaysAfterRedirect(t *testing.T) {
	t.Parallel()

	elsewhere, reached := heard(t, func(http.ResponseWriter, *http.Request) {})

	for _, status := range []int{
		http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
	} {
		address, got := heard(t, func(writer http.ResponseWriter, request *http.Request) {
			http.Redirect(writer, request, elsewhere, status)
		})

		for _, method := range []string{http.MethodGet, http.MethodPost} {
			sendAsAgent(t, withAgent(address, "harness=codex"), method)
			<-got
		}
	}

	if len(reached) != 0 {
		t.Errorf("another server gets %d requests, the first with %q", len(reached), <-reached)
	}
}
