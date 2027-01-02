// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	api "go.tbhb.dev/afakt/sdk/go/auth"
)

// The server of the program lets only its own user on its socket call these, and the use
// cases get that user as who changed something.
func TestRoutesAreForTheSocketsUser(t *testing.T) {
	t.Parallel()

	records, logs := new(stand), new(apitest.Log)
	mux := routes(t, records, slog.DiscardHandler, records.paste)
	transport := apitest.Serve(t, logs.Logger(), mux,
		httpserver.Options{Addresses: []string{"127.0.0.1:0"}})
	over := new(http.Client)
	over.Transport = new(http.Transport)
	base := "http://" + address(t, logs)

	for _, called := range []struct{ method, path string }{
		{http.MethodPost, route},
		{http.MethodGet, route},
		{http.MethodDelete, route + "/a-token"},
		{http.MethodGet, sessionRoute},
		{http.MethodDelete, sessionRoute + "/" + signInID},
	} {
		status, body := send(t, over, called.method, base+called.path)
		if status != http.StatusForbidden || !strings.Contains(body, `"NotAllowed"`) {
			t.Errorf("%s %s over TCP: got %d %s", called.method, called.path, status, body)
		}
	}

	if len(records.actors) != 0 {
		t.Errorf("a caller over TCP reached the use cases: %q", records.actors)
	}

	if callerstest.Named { // tbhb-dev/afakt#2500: a server on Windows knows no caller yet.
		changes(t, transport, records)
	}
}

// changes calls each route that changes something on the socket.
func changes(t *testing.T, transport *sdk.Client, records *stand) {
	t.Helper()

	client, err := api.NewClientWithResponses(transport.URL(), api.WithHTTPClient(transport))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	user, err := sockets.Self()
	if err != nil {
		t.Fatal(err)
	}

	_, createErr := client.CreateAuthTokenWithResponse(t.Context())
	_, tokenErr := client.DeleteAuthTokenWithResponse(t.Context(), "a-token")
	_, signInErr := client.DeleteAuthSessionWithResponse(t.Context(), signInID)

	err = errors.Join(createErr, tokenErr, signInErr)
	if err != nil || !slices.Equal(records.actors, []string{user, user, user}) {
		t.Errorf("actors = %q, %v", records.actors, err)
	}
}

// send sends a request without a body, and returns the status and the body.
func send(t *testing.T, using *http.Client, method, target string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, target, http.NoBody)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0, ""
	}

	response, err := using.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0, ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, string(body)
}

// address is where the server listens on TCP, as its log says once it runs.
func address(t *testing.T, logs *apitest.Log) string {
	t.Helper()

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if found := listening.FindStringSubmatch(logs.String()); found != nil {
			return found[1]
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("the server doesn't listen:", logs.String())

	return ""
}
