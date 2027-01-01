// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The routes for worker tokens over real TLS on loopback, with stand-ins for the
// records and the authority.
package workers_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/workers"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
)

const (
	signedJWT     = "head.the-join-token.signature"
	pasted        = "afakt_wt_the-pasted-string"
	route         = "/api/v1/worker-tokens"
	internalError = `"InternalError"`
)

var errBroken = errors.New("the stand-in is broken")

// stand is the records, the authority, and the writer of the pasted string.
type stand struct {
	records, signing, pasting error
}

func (s *stand) CreateWorkerToken(context.Context) (workers.Token, error) {
	return s.token(), s.records
}

func (s *stand) WorkerTokens(context.Context) ([]workers.Token, error) {
	used := s.token()
	used.ID, used.UsedBy = "a-used-token", "worker_01jzzzzzzzzzzzzzzzzzzzzzzz"

	return []workers.Token{s.token(), used}, s.records
}

func (s *stand) DeleteWorkerToken(_ context.Context, id string) error {
	switch id {
	case "a-token":
		return s.records
	case "a-used-token":
		return workers.ErrTokenUsed
	default:
		return workers.ErrTokenNotFound
	}
}

func (s *stand) JoinToken(context.Context, string) (identity.Token, error) {
	return identity.Token{
		Value: secrets.NewBytes([]byte(signedJWT)), ID: "a-jti", ExpiresAt: time.Time{},
	}, s.signing
}

func (s *stand) TrustBundle(context.Context) ([]byte, error) { return []byte(`{}`), nil }

func (s *stand) paste(joinToken secrets.Bytes, _ []byte) (string, error) {
	if s.pasting != nil {
		return "", fmt.Errorf("%w: %s", s.pasting, joinToken.Reveal())
	}

	return pasted, nil
}

func (s *stand) token() workers.Token {
	created := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	return workers.Token{
		ID:        "a-token",
		CreatedAt: created,
		ExpiresAt: created.Add(5 * time.Minute),
		UsedBy:    "",
	}
}

type logBuffer struct {
	mu   sync.Mutex
	text strings.Builder
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	count, _ := b.text.Write(p) // A builder never fails.

	return count, nil
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

func mux(t *testing.T, s *stand, logs io.Writer) *http.ServeMux {
	t.Helper()

	handler, err := workers.NewTokenHandler(workers.TokenDeps{
		Log: slog.New(slog.NewTextHandler(logs, nil)), Tokens: s, Authority: s, Paste: s.paste,
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return nil
	}

	routes := http.NewServeMux()
	handler.RegisterHTTP(routes)

	return routes
}

// call sends a request without a body, and returns the status and the body.
func call(t *testing.T, using *http.Client, method, address string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, address, http.NoBody)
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

type tokenCase struct {
	name, method, path string
	fails              func(*stand)
	status             int
	want               string
}

func tokenCases() []tokenCase {
	broken := fmt.Errorf("%w: disk on fire", errBroken)
	works := func(*stand) {}
	records := func(s *stand) { s.records = broken }
	signing := func(s *stand) { s.signing = broken }
	// The writer's error quotes the join token.
	pasting := func(s *stand) { s.pasting = broken }

	const (
		post, get = http.MethodPost, http.MethodGet
		created   = http.StatusCreated
		failed    = http.StatusInternalServerError
		unsigned  = http.StatusServiceUnavailable
	)

	return []tokenCase{
		{"create", post, route, works, created, `"token":"` + pasted + `"`},
		{"create without records", post, route, records, failed, internalError},
		{"create without a signature", post, route, signing, unsigned, `"SigningFailed"`},
		{"create without the string", post, route, pasting, failed, internalError},
		{
			"list", get, route, works, http.StatusOK,
			`"expiresAt":"2027-01-01T12:05:00Z","id":"a-used-token","usedBy":"worker_01j`,
		},
		{"list without records", get, route, records, failed, internalError},
	}
}

func deletionCases() []tokenCase {
	works := func(*stand) {}
	cancelled := func(s *stand) { s.records = context.Canceled }

	const (
		del      = http.MethodDelete
		one      = route + "/a-token"
		missing  = http.StatusNotFound
		conflict = http.StatusConflict
		stopped  = http.StatusServiceUnavailable
	)

	return []tokenCase{
		{"delete", del, one, works, http.StatusNoContent, ""},
		{"delete a used one", del, route + "/a-used-token", works, conflict, `"WorkerTokenUsed"`},
		{"delete another", del, route + "/" + pasted, works, missing, `"NotFound"`},
		{"delete, cancelled", del, one, cancelled, stopped, `"Cancelled"`},
		// The group's other routes aren't this handler's.
		{"list workers", http.MethodGet, "/api/v1/workers", works, missing, ""},
	}
}

func TestWorkerTokens(t *testing.T) {
	t.Parallel()

	for _, test := range append(tokenCases(), deletionCases()...) {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			records, logs := new(stand), new(logBuffer)
			test.fails(records)

			server := httptest.NewTLSServer(mux(t, records, logs))
			t.Cleanup(server.Close)

			status, body := call(t, server.Client(), test.method, server.URL+test.path)
			if status != test.status || !strings.Contains(body, test.want) {
				t.Errorf("got %d %s", status, body)
			}

			said := body + logs.String()
			if strings.Contains(said, signedJWT) {
				t.Errorf("an answer or the log has the join token: %s", said)
			}

			if test.status != http.StatusCreated && strings.Contains(said, pasted) {
				t.Errorf("an answer or the log has the pasted string: %s", said)
			}

			if strings.Contains(logs.String(), pasted) {
				t.Errorf("the log has the pasted string: %s", logs.String())
			}
		})
	}
}

// The server of the program lets only its own user on its socket call these.
func TestWorkerTokensAreForTheSocketsUser(t *testing.T) {
	t.Parallel()

	logs := new(logBuffer)
	server := httpserver.New(
		slog.New(slog.NewTextHandler(logs, nil)),
		mux(t, new(stand), io.Discard),
		httpserver.Options{Addresses: []string{"127.0.0.1:0"}},
	)

	ctx, cancel := context.WithCancel(t.Context())

	err := server.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(ctx) }()

	t.Cleanup(func() {
		cancel()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	var found []string

	for deadline := time.After(10 * time.Second); len(found) < 2; {
		select {
		case <-deadline:
			t.Fatal("the server doesn't listen")
		case <-time.After(10 * time.Millisecond):
			found = listening.FindStringSubmatch(logs.String())
		}
	}

	transport := new(http.Transport)
	transport.DisableKeepAlives = true
	using := new(http.Client)
	using.Transport = transport

	for _, called := range []struct{ method, path string }{
		{http.MethodPost, route}, {http.MethodGet, route}, {http.MethodDelete, route + "/a-token"},
	} {
		status, body := call(t, using, called.method, "http://"+found[1]+called.path)
		if status != http.StatusForbidden || !strings.Contains(body, `"NotAllowed"`) {
			t.Errorf("%s %s over TCP: got %d %s", called.method, called.path, status, body)
		}
	}
}

func TestNewTokenHandlerNeedsItsDependencies(t *testing.T) {
	t.Parallel()

	s := new(stand)

	_, err := workers.NewTokenHandler(
		workers.TokenDeps{Log: nil, Tokens: s, Authority: s, Paste: s.paste},
	)
	if err == nil {
		t.Error("a handler without a log")
	}
}
