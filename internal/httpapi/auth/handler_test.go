// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The routes of auth behind a real server on loopback, with stand-ins for the use cases,
// the authority, and the writer of the pasted string.
package auth_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/auth"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const (
	signInID     = "a-sign-in"
	signed       = "head.the-sign-in-token.signature"
	pasted       = "afakt_af_the-pasted-string"
	route        = "/api/v1/auth/tokens"
	sessionRoute = "/api/v1/auth/sessions"
)

var errBroken = errors.New("the stand-in is broken")

// stand is the use cases, the authority, and the writer of the pasted string.
type stand struct {
	records, bundle, pasting error
	created                  int
	actors                   []string
}

func (s *stand) CreateToken(
	_ context.Context, actor string,
) (identity.AFToken, identity.Token, error) {
	s.created++
	s.actors = append(s.actors, actor)

	return token("a-token", time.Time{}), identity.Token{
		Value: secrets.NewBytes([]byte(signed)), ID: "a-jti", ExpiresAt: time.Time{},
	}, s.records
}

func (s *stand) ListTokens(context.Context) ([]identity.AFToken, error) {
	used := token("a-used-token", time.Date(2027, 1, 1, 12, 1, 0, 0, time.UTC))

	return []identity.AFToken{token("a-token", time.Time{}), used}, s.records
}

func (s *stand) DeleteToken(_ context.Context, actor, id string) error {
	s.actors = append(s.actors, actor)

	switch id {
	case "a-token":
		return s.records
	case "a-used-token":
		return fmt.Errorf("delete: %w", identity.ErrAFTokenUsed)
	default:
		return fmt.Errorf("delete: %w", identity.ErrAFTokenNotFound)
	}
}

func (s *stand) ListSignIns(context.Context) ([]identity.AFSignIn, error) {
	var signedIn identity.AFSignIn

	signedIn.ID, signedIn.Computer = signInID, "studio"
	signedIn.SignedInAt = time.Date(2027, 1, 1, 12, 1, 0, 0, time.UTC)
	listed := signedIn
	listed.CertificateUntil = signedIn.SignedInAt.Add(24 * time.Hour)

	return []identity.AFSignIn{signedIn, listed}, s.records
}

func (s *stand) DeleteSignIn(_ context.Context, actor, id string) error {
	s.actors = append(s.actors, actor)

	if id != signInID {
		return fmt.Errorf("delete: %w", identity.ErrAFSignInNotFound)
	}

	return s.records
}

func (s *stand) TrustBundle(context.Context) ([]byte, error) { return []byte(`{}`), s.bundle }

func (s *stand) paste(joinToken secrets.Bytes, _ []byte) (string, error) {
	if s.pasting != nil {
		return "", fmt.Errorf("%w: %s", s.pasting, joinToken.Reveal())
	}

	return pasted, nil
}

func token(id string, used time.Time) identity.AFToken {
	var one identity.AFToken

	one.ID, one.UsedAt = id, used
	one.ExpiresAt = time.Date(2027, 1, 1, 12, 5, 0, 0, time.UTC)

	if !used.IsZero() {
		one.AFID, one.Computer = signInID, "studio"
	}

	return one
}

// call serves one request of the routes, and returns the status, the body, and the log.
func call(t *testing.T, s *stand, method, path string) (int, string, string) {
	t.Helper()

	logs := new(strings.Builder)
	answer := httptest.NewRecorder()
	routes(t, s, slog.NewTextHandler(logs, nil), s.paste).ServeHTTP(
		answer, httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody),
	)

	return answer.Code, answer.Body.String(), logs.String()
}

func routes(
	t *testing.T, s *stand, logs slog.Handler, paste func(secrets.Bytes, []byte) (string, error),
) *http.ServeMux {
	t.Helper()

	handler, err := auth.New(auth.Deps{
		Log: slog.New(logs), SignIns: s, Authority: s, Paste: paste,
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return nil
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return mux
}

type routeCase struct {
	name, method, path string
	fails              func(*stand)
	status             int
	want               string
}

func routeCases() []routeCase {
	broken := fmt.Errorf("%w: disk on fire", errBroken)
	works := func(*stand) {}
	records := func(s *stand) { s.records = broken }
	bundle := func(s *stand) { s.bundle = broken }
	// The writer's error quotes the token.
	pasting := func(s *stand) { s.pasting = broken }

	const (
		post, get = http.MethodPost, http.MethodGet
		listed    = http.StatusOK
		failed    = http.StatusInternalServerError
		internal  = `"InternalError"`
	)

	return []routeCase{
		{"create", post, route, works, http.StatusCreated, `"token":"` + pasted + `"`},
		{"create without records", post, route, records, failed, internal},
		{"create without a bundle", post, route, bundle, failed, internal},
		{"create without the string", post, route, pasting, failed, internal},
		{
			"list tokens", get, route, works, listed,
			`[{"expiresAt":"2027-01-01T12:05:00Z","id":"a-token"},` +
				`{"expiresAt":"2027-01-01T12:05:00Z","id":"a-used-token",` +
				`"usedBy":{"computer":"studio","sessionID":"a-sign-in"}}]`,
		},
		{"list no tokens", get, route, records, failed, internal},
		{
			"list sign-ins", get, sessionRoute, works, listed,
			`[{"computer":"studio","id":"a-sign-in","signedInAt":"2027-01-01T12:01:00Z"},` +
				`{"certificateExpiresAt":"2027-01-02T12:01:00Z","computer":"studio",`,
		},
		{"list no sign-ins", get, sessionRoute, records, failed, internal},
	}
}

func deletionCases() []routeCase {
	works := func(*stand) {}
	cancelled := func(s *stand) { s.records = context.Canceled }

	const (
		del      = http.MethodDelete
		one      = route + "/a-token"
		done     = http.StatusNoContent
		missing  = http.StatusNotFound
		conflict = http.StatusConflict
		stopped  = http.StatusServiceUnavailable
	)

	used := route + "/a-used-token"

	return []routeCase{
		{"delete a token", del, one, works, done, ""},
		{"delete a used one", del, used, works, conflict, "`afakt auth delete ID`"},
		{"the code of a used one", del, used, works, conflict, `"TokenUsed"`},
		{"delete another", del, route + "/" + pasted, works, missing, `"NotFound"`},
		{"delete, cancelled", del, one, cancelled, stopped, `"Cancelled"`},
		{"delete a sign-in", del, sessionRoute + "/" + signInID, works, done, ""},
		{"delete another sign-in", del, sessionRoute + "/" + pasted, works, missing, `"NotFound"`},
	}
}

func TestRoutes(t *testing.T) {
	t.Parallel()

	for _, test := range append(routeCases(), deletionCases()...) {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			records := new(stand)
			test.fails(records)

			status, body, logs := call(t, records, test.method, test.path)
			if status != test.status || !strings.Contains(body, test.want) {
				t.Errorf("got %d %s", status, body)
			}

			if strings.Contains(body+logs, signed) {
				t.Errorf("an answer or the log has the token: %s %s", body, logs)
			}

			if strings.Contains(logs, pasted) ||
				test.status != http.StatusCreated && strings.Contains(body, pasted) {
				t.Errorf("an answer or the log has the pasted string: %s %s", body, logs)
			}
		})
	}
}

// Without an address for af, the server creates no token.
func TestCreateWithoutAnAddress(t *testing.T) {
	t.Parallel()

	records, answer := new(stand), httptest.NewRecorder()
	routes(t, records, slog.DiscardHandler, nil).ServeHTTP(
		answer, httptest.NewRequestWithContext(t.Context(), http.MethodPost, route, http.NoBody),
	)

	body := answer.Body.String()
	if answer.Code != http.StatusConflict || !strings.Contains(body, `"AFAPIOriginNotSet"`) ||
		!strings.Contains(body, "server.af_api_origin") || len(records.actors) != 0 {
		t.Errorf("got %d %s, after %d tokens", answer.Code, body, len(records.actors))
	}
}

func TestNewNeedsItsDependencies(t *testing.T) {
	t.Parallel()

	records := new(stand)

	_, err := auth.New(auth.Deps{Log: nil, SignIns: records, Authority: records, Paste: nil})
	if err == nil {
		t.Error("a handler without a log")
	}
}
