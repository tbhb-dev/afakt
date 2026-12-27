// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	chatGPT      = "chatgpt.com"
	codexAccount = "acct-made-up-7f31"
	codexAccess  = "e30.eyJleHAiOjI1MzQwMjMwMDc5OX0.made-up"
	codexAuth    = `{"OPENAI_API_KEY":null,"auth_mode":"chatgpt","tokens":{` +
		`"id_token":"e30.e30.made-up","access_token":"` + codexAccess + `",` +
		`"refresh_token":"made-up","account_id":"` + codexAccount + `"},` +
		`"last_refresh":"2026-12-25T00:00:00Z"}`
	codexHead = " HTTP/1.1\r\nhost: " + network.ModelName + "\r\nauthorization: Bearer placeholder\r\n"
)

// createCodexProfile makes codex:try in the database that the server opens later.
func createCodexProfile(t *testing.T, folder string, values secrets.ValueStore) {
	t.Helper()

	store, _, err := sqlite.Folder{State: folder, Log: nil}.Open(t.Context())
	requireOK(t, err)

	service := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(),
		deploymentOf(t, store))

	var record secret.Secret

	record.ProjectID, record.Type = defaultProject, secret.CodexLogin
	record.Name, record.Expiry = "codex", secret.ExpiryUnknown
	created, err := service.Create(t.Context(), "tester", record, []byte(codexAuth))
	requireOK(t, err)

	_, err = llmprofiles.New(store, store, service).Create(t.Context(), defaultProject,
		"codex", "try", created.ID)
	requireOK(t, errors.Join(err, store.Close()))
}

// The head that chatgpt.com gets differs from Codex's in the token, the account, and
// the host alone. A request without an account line gets one.
func TestCodexReachesChatGPT(t *testing.T) {
	t.Parallel()

	seen, replies := make(chan string, 1), make(chan string, 1)
	upstream := recordProvider(t, chatGPT, seen, replies)
	ask := harness(t, serveModels(t, upstream, new(httpapi.Requests)), "codex:try")
	atProvider := strings.NewReplacer("Bearer placeholder", "Bearer "+codexAccess,
		"account-id: placeholder", "account-id: "+codexAccount,
		"host: "+network.ModelName, "host: "+chatGPT)

	const (
		post = "POST /backend-api/codex/responses" + codexHead + "chatgpt-account-id: placeholder\r\n" +
			"x-B: 2\r\ncontent-length: 2\r\nX-a: 1\r\n\r\n{}"
		get = "GET /backend-api/codex/models?client_version=1" + codexHead + "x-B: 2\r\n\r\n"
	)

	for request, want := range map[string]string{
		post: atProvider.Replace(post),
		get: strings.TrimSuffix(atProvider.Replace(get), "\r\n") +
			"ChatGPT-Account-ID: " + codexAccount + "\r\n\r\n",
	} {
		replies <- "HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\ntheirs"

		got := text(t, ask(request)) //nolint:bodyclose // text closes it.
		if sent := <-seen; sent != want || !strings.HasSuffix(got, "\r\n\r\ntheirs") {
			t.Errorf("the provider got\n%q\nwant\n%q\nand Codex got %q", sent, want, got)
		}
	}
}

// events answers with two events, and waits for next before the second one. If next
// then says to cut, the answer ends in the middle of the stream.
func events(next <-chan bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, "data: one\n\n")
		_ = http.NewResponseController(writer).Flush()

		select {
		case cut := <-next:
			if cut {
				panic(http.ErrAbortHandler)
			}

			_, _ = io.WriteString(writer, "data: two\n\n")
		case <-request.Context().Done():
		}
	}
}

// Each event reaches Codex before ChatGPT sends the next, a cut answer doesn't look
// complete, and a WebSocket gets the status after which Codex goes on over HTTP.
func TestCodexStream(t *testing.T) {
	t.Parallel()

	next := make(chan bool)
	upstream := llmupstreamtest.ServeTLS(t, chatGPT, events(next))
	ask := harness(t, serveModels(t, upstream, new(httpapi.Requests)), "codex:try")

	const request = "POST /backend-api/codex/responses" + codexHead + "content-length: 2\r\n\r\n{}"

	for _, cut := range []bool{false, true} {
		answer := ask(request)
		first := make([]byte, len("data: one\n\n"))
		_, err := io.ReadFull(answer.Body, first)

		if err != nil || string(first) != "data: one\n\n" {
			t.Fatalf("got %q, %v", first, err)
		}

		next <- cut

		rest, err := io.ReadAll(answer.Body)
		if (err != nil) != cut || (!cut && string(rest) != "data: two\n\n") {
			t.Errorf("cut %t: the rest is %q, %v", cut, rest, err)
		}

		_ = answer.Body.Close() // A cut body reports the cut once more.
	}

	upgrade := ask("GET /backend-api/codex/responses" + codexHead + "upgrade: websocket\r\n\r\n")
	requireOK(t, upgrade.Body.Close())

	if upgrade.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("a WebSocket got %d", upgrade.StatusCode)
	}
}
