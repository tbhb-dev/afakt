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
	"go.tbhb.dev/afakt/internal/platform/httpserver"
)

const (
	joinToken = "head.the-join-token.signature"
	pasted    = "afakt_wt_the-pasted-string"
	tokens    = "/api/v1/worker-tokens"
)

var errBroken = errors.New("the stand-in is broken")

// stand is the records, the authority, and the writer of the pasted string.
type stand struct {
	records, signing, pasting error
	ended                     time.Time // The end that the authority got.
}

func (s *stand) token() workers.Token {
	created := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	return workers.Token{ID: "a-token", CreatedAt: created, ExpiresAt: created.Add(5 * time.Minute), UsedBy: ""}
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

func (s *stand) JoinToken(_ context.Context, _ string, expiresAt time.Time) (string, error) {
	s.ended = expiresAt

	return joinToken, s.signing
}

func (s *stand) TrustBundle(context.Context) ([]byte, error) { return []byte(`{}`), nil }

func (s *stand) paste(token string, _ []byte) (string, error) {
	if s.pasting != nil {
		return "", fmt.Errorf("%w: %s", s.pasting, token)
	}

	return pasted, nil
}

type logBuffer struct {
	mu   sync.Mutex
	text strings.Builder
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.Write(p)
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

func TestWorkerTokens(t *testing.T) {
	t.Parallel()

	broken := fmt.Errorf("%w: disk on fire", errBroken)

	for _, test := range []struct {
		name, method, path string
		stand              stand
		status             int
		want               string
	}{
		{"create", http.MethodPost, tokens, stand{}, http.StatusCreated, `"token":"` + pasted + `"`},
		{"create without records", http.MethodPost, tokens, stand{records: broken},
			http.StatusInternalServerError, `"InternalError"`},
		{"create without a signature", http.MethodPost, tokens, stand{signing: broken},
			http.StatusServiceUnavailable, `"SigningFailed"`},
		// The writer's error quotes the join token.
		{"create without the string", http.MethodPost, tokens, stand{pasting: broken},
			http.StatusInternalServerError, `"InternalError"`},
		{"list", http.MethodGet, tokens, stand{}, http.StatusOK,
			`"expiresAt":"2027-01-01T12:05:00Z","id":"a-used-token","usedBy":"worker_01j`},
		{"list without records", http.MethodGet, tokens, stand{records: broken},
			http.StatusInternalServerError, `"InternalError"`},
		{"delete", http.MethodDelete, tokens + "/a-token", stand{}, http.StatusNoContent, ""},
		{"delete a used one", http.MethodDelete, tokens + "/a-used-token", stand{}, http.StatusConflict,
			`"WorkerTokenUsed"`},
		{"delete another", http.MethodDelete, tokens + "/" + pasted, stand{}, http.StatusNotFound,
			`"NotFound"`},
		{"delete, cancelled", http.MethodDelete, tokens + "/a-token", stand{records: context.Canceled},
			http.StatusServiceUnavailable, `"Cancelled"`},
		// The group's other routes aren't this handler's.
		{"list workers", http.MethodGet, "/api/v1/workers", stand{}, http.StatusNotFound, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			logs := &logBuffer{}
			server := httptest.NewTLSServer(mux(t, &test.stand, logs))
			t.Cleanup(server.Close)

			status, body := call(t, server.Client(), test.method, server.URL+test.path)
			if status != test.status || !strings.Contains(body, test.want) {
				t.Errorf("got %d %s", status, body)
			}

			said := body + logs.String()
			if strings.Contains(said, joinToken) {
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

	logs := &logBuffer{}
	server := httpserver.New(slog.New(slog.NewTextHandler(logs, nil)), mux(t, &stand{}, io.Discard),
		httpserver.Options{Addresses: []string{"127.0.0.1:0"}})

	ctx, cancel := context.WithCancel(t.Context())
	if err := server.Start(ctx); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(ctx) }()

	t.Cleanup(func() {
		cancel()

		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	var found []string

	for deadline := time.After(10 * time.Second); len(found) < 2; {
		select {
		case <-deadline:
			t.Fatal("the server doesn't listen")
		default:
			found = listening.FindStringSubmatch(logs.String())
		}
	}

	using := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

	for _, route := range []struct{ method, path string }{
		{http.MethodPost, tokens}, {http.MethodGet, tokens}, {http.MethodDelete, tokens + "/a-token"},
	} {
		status, body := call(t, using, route.method, "http://"+found[1]+route.path)
		if status != http.StatusForbidden || !strings.Contains(body, `"NotAllowed"`) {
			t.Errorf("%s %s over TCP: got %d %s", route.method, route.path, status, body)
		}
	}
}

func TestNewTokenHandlerNeedsItsDependencies(t *testing.T) {
	t.Parallel()

	s := &stand{}

	_, err := workers.NewTokenHandler(workers.TokenDeps{Log: nil, Tokens: s, Authority: s, Paste: s.paste})
	if err == nil {
		t.Error("a handler without a log")
	}
}
