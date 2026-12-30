// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go.tbhb.dev/afakt/internal/domain/forge"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const installed, granted = `{"id":7,"app_slug":"afakt-test"}`,
	`{"token":"ghs_standin","expires_at":"2027-01-01T00:00:00Z"}`

// gitHub is the transport in place of GitHub, so no socket keeps a synctest clock still.
type gitHub func(*http.Request) (*http.Response, error)

func (g gitHub) RoundTrip(req *http.Request) (*http.Response, error) { return g(req) }

func answer(status int, body string) *http.Response {
	// A followed redirect would make another call.
	res := new(http.Response)
	res.StatusCode, res.Body = status, io.NopCloser(strings.NewReader(body))
	res.Header = http.Header{"Location": {"https://elsewhere.invalid/"}}

	return res
}

// with gives one request the status and body, gives the other one a good answer, and counts both. With the
// status 0, the request fails at once, with the statement in the transport's error.
func with(method string, status int, body string, calls *int) gitHub {
	return func(req *http.Request) (*http.Response, error) {
		*calls++

		res := answer(201, granted)
		if req.Method == http.MethodGet {
			res = answer(200, installed)
		}

		if req.Method == method && req.URL.Host == "api.github.com" {
			res = answer(status, body)
		}

		if req.Method == method && status == 0 {
			sent := req.Header.Get("Authorization")

			return nil, fmt.Errorf("%w: sent %s", errors.ErrUnsupported, sent)
		}

		return res, nil
	}
}

// newApp has its key as PKCS #1.
func newApp(tb testing.TB) (*rsa.PrivateKey, forge.App) {
	tb.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		tb.Fatal(err)
	}

	der := x509.MarshalPKCS1PrivateKey(key)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Headers: nil, Bytes: der}

	return key, forge.App{ID: 4711, Key: secret.NewBytes(pem.EncodeToMemory(block))}
}

func repo() forge.Repository { return forge.Repository{Owner: "octocat", Name: "Hello-World"} }

func write() map[string]string { return map[string]string{"contents": "write"} }

func ask(ctx context.Context, app forge.App, stand gitHub) (Token, error) {
	return newClient(stand).Token(ctx, app, repo(), write())
}

func TestToken(t *testing.T) {
	t.Parallel()

	key, app := newApp(t)
	// The other tests use PKCS #1.
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	app.Key = secret.NewBytes(pem.EncodeToMemory(&pem.Block{Type: "", Headers: nil, Bytes: der}))

	var asked, statement string

	token, err := ask(t.Context(), app, func(req *http.Request) (*http.Response, error) {
		statement = strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		body, _ := io.ReadAll(req.Body)
		asked += req.Method + " " + req.URL.String() + " " + string(body)

		return with("", 0, "", new(int))(req)
	})
	// The value, then the token as it prints.
	got := fmt.Sprintf("%s %v", token.Value.Reveal(), token)
	if err != nil || got != "ghs_standin {[secret] 2027-01-01 00:00:00 +0000 UTC afakt-test}" {
		t.Fatalf("token = %+v, %v", token, err)
	}

	want := "GET https://api.github.com/repos/octocat/Hello-World/installation " +
		"POST https://api.github.com/app/installations/7/access_tokens " +
		`{"permissions":{"contents":"write"},"repositories":["Hello-World"]}`
	if asked != want {
		t.Error("asked", asked)
	}

	verify(t, statement, &key.PublicKey)
}

// verify checks a statement as GitHub does: the signature, the App, and a life of less than ten minutes.
func verify(t *testing.T, statement string, key *rsa.PublicKey) {
	t.Helper()

	object, err := jose.ParseSignedCompact(statement, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || object == nil {
		t.Error("not a statement", err)

		return
	}

	var iat, exp int64

	payload, err := object.Verify(key)
	_, scanErr := fmt.Sscanf(string(payload), `{"exp":%d,"iat":%d,"iss":"4711"}`, &exp, &iat)

	if now := time.Now().Unix(); err != nil || scanErr != nil || iat > now-59 || exp <= now ||
		exp-iat >= 600 {
		t.Errorf("claims = %s, %v, %v", payload, err, scanErr)
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)

	for _, test := range []struct {
		method, body  string
		status, calls int // Nothing tries again, and nothing follows.
		want          forge.Kind
	}{
		{http.MethodGet, "", 0, 1, forge.Unavailable},
		{http.MethodGet, "", 401, 1, forge.KeyRefused},
		{http.MethodGet, `{"message":"Integration not found"}`, 404, 1, forge.KeyRefused}, // Seen.
		{http.MethodGet, "", 301, 1, forge.Moved},
		{http.MethodGet, `{"id":7}`, 200, 2, forge.Unavailable}, // No slug.
		{http.MethodPost, "", 422, 2, forge.Refused},
		{http.MethodPost, "secondary rate limit", 403, 2, forge.NotBefore},
		{http.MethodPost, "", 503, 2, forge.Unavailable},
	} {
		calls := 0
		_, err := ask(t.Context(), app, with(test.method, test.status, test.body, &calls))

		// The text is the kind's alone, so nothing that was sent or answered is in it.
		_, ok := errors.AsType[*forge.Error](err)
		if !ok || err.Error() != string(test.want) || calls != test.calls {
			t.Errorf("%d: error = %v after %d calls", test.status, err, calls)
		}
	}
}

func TestSendsNothing(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)
	calls := 0
	check := func(app forge.App, repo forge.Repository, permissions map[string]string, want forge.Kind) {
		_, err := newClient(with("", 0, "", &calls)).Token(t.Context(), app, repo, permissions)

		failure, ok := errors.AsType[*forge.Error](err)
		if !ok || failure.Kind != want || calls != 0 {
			t.Errorf("%v %v: error = %v after %d calls", repo, permissions, err, calls)
		}
	}

	check(forge.App{ID: 0, Key: app.Key}, repo(), write(), forge.Invalid)
	check(app, forge.Repository{Owner: "..", Name: "x/y"}, write(), forge.Invalid)
	check(app, repo(), map[string]string{}, forge.Invalid)
	check(forge.App{ID: 1, Key: secret.NewBytes([]byte("key"))}, repo(), write(), forge.KeyRefused)
}

func TestSilence(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)

	synctest.Test(t, func(t *testing.T) {
		// Each request alone ends in time, and both together don't.
		slow := gitHub(func(req *http.Request) (*http.Response, error) {
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(20 * time.Second):
				return answer(200, installed), nil
			}
		})
		// The caller's deadline passes first, then the limit of the call.
		for _, deadline := range []time.Duration{time.Second, time.Hour} {
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			start := time.Now()
			_, err := ask(ctx, app, slow)

			cancel()

			if err == nil || time.Since(start) != min(deadline, callLimit) ||
				errors.Is(err, context.DeadlineExceeded) != (deadline < callLimit) {
				t.Errorf("error = %v after %s", err, time.Since(start))
			}
		}
	})
}

// FuzzAnswer gives one of the two requests any answer.
func FuzzAnswer(f *testing.F) {
	_, app := newApp(f)
	// Without the limit, this would be a good answer.
	f.Add(true, 201, granted+strings.Repeat(" ", maxAnswer))

	f.Fuzz(func(t *testing.T, post bool, status int, body string) {
		method := map[bool]string{true: http.MethodPost, false: http.MethodGet}[post]

		token, err := ask(t.Context(), app, with(method, status, body, new(int)))
		_, typed := errors.AsType[*forge.Error](err)

		if err == nil && (len(body) > maxAnswer || len(token.Value.Reveal()) == 0) ||
			err != nil && !typed {
			t.Errorf("%d bytes: token %v, error %v", len(body), token, err)
		}
	})
}
