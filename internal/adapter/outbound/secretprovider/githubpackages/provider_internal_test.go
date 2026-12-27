// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubpackages

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const validUser = `{"login":"tbhb-agent"}`

var errUnexpectedRequest = errors.New("unexpected request")

type tokenPerson struct {
	secrets.Person

	value    port.SecretValue
	question port.SecretQuestion
}

func (p *tokenPerson) Ask(_ context.Context, q port.SecretQuestion) (port.SecretValue, error) {
	p.question = q

	return p.value, nil
}

func TestCreate(t *testing.T) {
	t.Parallel()

	provider := New(nil, nil)

	for _, input := range []struct {
		given, want string
		code        port.SecretCode
	}{
		{" \n" + fakeToken() + "\t ", fakeToken(), ""},
		{"ghp_" + strings.Repeat("b", 251), "ghp_" + strings.Repeat("b", 251), ""},
		{"ghp_" + strings.Repeat("b", 35), "", port.SecretValueInvalid},
		{"ghp_" + strings.Repeat("b", 252), "", port.SecretValueInvalid},
		{"ghp_" + strings.Repeat("b", 35) + "-", "", port.SecretValueInvalid},
		{"github_pat_" + strings.Repeat("A", 80), "", port.SecretValueInvalid},
	} {
		var person tokenPerson

		person.value = port.NewSecretValue([]byte(input.given))

		result, err := provider.Create(t.Context(), "", &person, port.SecretOptions{Browser: false})
		assertCode(t, err, input.code)

		if string(result.Value.Reveal()) != input.want || !person.question.Hidden ||
			person.question.File || strings.Contains(fmt.Sprint(err), input.given) {
			t.Fatal("creation did not read a hidden token or produced the wrong value")
		}
	}
}

func fakeToken() string { return "ghp_" + strings.Repeat("X", 36) }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func assertCode(t *testing.T, err error, code port.SecretCode) {
	t.Helper()

	got, ok := errors.AsType[*port.SecretError](err)
	if code == "" && err != nil || code != "" && (!ok || got.Code != code || got.Granted) {
		t.Errorf("expected code %q, got an unexpected error", code)
	}
}

//nolint:paralleltest // Captures the default logger to check for leaks.
func TestCheck(t *testing.T) {
	var logs bytes.Buffer

	defer slog.SetDefault(slog.Default())

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	expires := now.Add(366 * 24 * time.Hour)
	date, token, scopes := expires.Format(utcDate), fakeToken(), []string{"read:packages"}

	for _, test := range []struct {
		name, body, date string
		scopes           []string
		status           int
		code             port.SecretCode
	}{
		{"UTC", validUser, date, scopes, 200, ""},
		{"offset", validUser, "2027-12-25 17:00:00 -0700", scopes, 200, ""},
		{"second scope", validUser, date, []string{"read:packages, repo"}, 200, port.SecretValueRefused},
		{"missing scope", validUser, date, nil, 200, port.SecretValueRefused},
		{"other user", `{"login":"somebody-else"}`, date, scopes, 200, port.SecretValueRefused},
		{"missing date", validUser, "", scopes, 200, port.SecretValueRefused},
		{"too far", validUser, expires.Add(24 * time.Hour).Format(utcDate), scopes, 200, port.SecretValueRefused},
		{"unknown zone", validUser, strings.ReplaceAll(date, "UTC", "GMT"), scopes, 200, port.SecretCheckFailed},
		{"large answer", validUser + strings.Repeat(" ", 256<<10), date, scopes, 200, port.SecretCheckFailed},
		{"bad JSON", token, date, scopes, 200, port.SecretCheckFailed},
		{"refused", token, date, scopes, 401, port.SecretValueRefused},
		{"unavailable", token, date, scopes, 500, port.SecretCheckFailed},
		{"redirect", token, date, scopes, 302, port.SecretCheckFailed},
	} {
		requests := 0
		client := new(http.Client)

		client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			requests++

			if r.Method+" "+r.URL.String() != "GET https://api.github.com/user" ||
				r.Header.Get("Authorization") != "Bearer "+token {
				return nil, errUnexpectedRequest
			}

			res := new(http.Response)
			res.StatusCode, res.Body = test.status, io.NopCloser(strings.NewReader(test.body))
			res.Header = http.Header{scopeHeader: test.scopes, expiryHeader: {test.date}}
			res.Header.Set("Location", "/redirected")

			return res, nil
		})

		provider := New(client, func() time.Time { return now })
		acct, err := provider.Check(t.Context(), "", port.NewSecretValue([]byte(token)))
		assertCode(t, err, test.code)

		if requests != 1 || strings.Contains(fmt.Sprint(err, logs.String()), token) ||
			test.code == "" && (acct.Name != "tbhb-agent" || !acct.Expires.Equal(expires)) {
			t.Errorf("%s: unexpected request count, account, expiration, or a leak", test.name)
		}
	}
}

func FuzzReadAccount(f *testing.F) {
	f.Fuzz(func(t *testing.T, body, date string) {
		now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
		res := new(http.Response)
		res.Body = io.NopCloser(strings.NewReader(body))
		res.Header = http.Header{scopeHeader: {"read:packages"}, expiryHeader: {date}}

		acct, err := readAccount(t.Context(), res, now)
		if err == nil && (acct.Name != "tbhb-agent" || acct.Expires.IsZero() ||
			acct.Expires.After(now.Add(366*24*time.Hour)) ||
			(date != acct.Expires.Format(utcDate) && len(date) != len(offsetDate))) {
			t.Fatal("accepted an account without the required identity or expiration")
		}
	})
}
