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

	"go.tbhb.dev/afakt/internal/domain/port"
)

const validUser = `{"login":"tbhb-agent"}`

var errUnexpectedRequest = errors.New("unexpected request")

type tokenPerson struct {
	port.SecretPerson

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
	date, scope, token := expires.Format(utcDate), "read:packages", fakeToken()

	for _, test := range []struct {
		name, scopes, body, date string
		status                   int
		code                     port.SecretCode
	}{
		{"UTC", scope, validUser, date, 200, ""},
		{"offset", scope, validUser, "2027-12-25 17:00:00 -0700", 200, ""},
		{"second scope", scope + ", repo", validUser, date, 200, port.SecretValueRefused},
		{"missing scope", "", validUser, date, 200, port.SecretValueRefused},
		{"other user", scope, `{"login":"somebody-else"}`, date, 200, port.SecretValueRefused},
		{"missing date", scope, validUser, "", 200, port.SecretValueRefused},
		{"too far", scope, validUser, expires.Add(24 * time.Hour).Format(utcDate), 200, port.SecretValueRefused},
		{"unknown zone", scope, validUser, strings.ReplaceAll(date, "UTC", "GMT"), 200, port.SecretCheckFailed},
		{"large answer", scope, validUser + strings.Repeat(" ", 256<<10), date, 200, port.SecretCheckFailed},
		{"bad JSON", scope, token, date, 200, port.SecretCheckFailed},
		{"refused", scope, token, date, 401, port.SecretValueRefused},
		{"unavailable", scope, token, date, 500, port.SecretCheckFailed},
		{"redirect", scope, token, date, 302, port.SecretCheckFailed},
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
			res.Header = http.Header{"Location": {"/redirected"}, expiryHeader: {test.date}}

			if test.scopes != "" {
				res.Header.Set(scopeHeader, test.scopes)
			}

			return res, nil
		})

		provider := New(client, func() time.Time { return now })
		acct, err := provider.Check(t.Context(), "", port.NewSecretValue([]byte(token)))
		assertCode(t, err, test.code)

		if requests != 1 || strings.Contains(fmt.Sprint(err, logs.String()), token) {
			t.Errorf("%s: unexpected request count or a leak", test.name)
		}

		if test.code == "" && (acct.Name != "tbhb-agent" || !acct.Expires.Equal(expires)) {
			t.Errorf("%s: unexpected account or expiration", test.name)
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
