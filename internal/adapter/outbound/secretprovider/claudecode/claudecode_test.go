// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const testPrefix = "sk-ant-"

func testToken() string { return testPrefix + "oat01-" + strings.Repeat("a", 40) }

type fakePerson struct {
	port.SecretPerson

	shown    []string
	question port.SecretQuestion
	asks     int
	answer   port.SecretValue
	showErr  error
	askErr   error
}

func (p *fakePerson) Show(_ context.Context, line string) error {
	p.shown = append(p.shown, line)

	return p.showErr
}

func (p *fakePerson) Ask(
	_ context.Context, question port.SecretQuestion,
) (port.SecretValue, error) {
	p.asks++
	p.question = question

	return p.answer, p.askErr
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	return &buf
}

func requireCode(t *testing.T, err error, code port.SecretCode, secrets ...string) {
	t.Helper()

	if code == "" {
		if err != nil {
			t.Fatal(err)
		}

		return
	}

	got, ok := errors.AsType[*port.SecretError](err)
	if !ok || got.Code != code || got.Granted {
		t.Fatalf("want %q, got %v", code, err)
	}

	noLeak(t, fmt.Sprintf("%v %+v %#v", err, err, err), secrets...)
}

func noLeak(t *testing.T, text string, secrets ...string) {
	t.Helper()

	for _, secret := range secrets {
		if secret != "" && strings.Contains(text, secret) {
			t.Fatal("leaked sensitive text")
		}
	}
}

func TestClaudeSpec(t *testing.T) {
	t.Parallel()

	want := []string{"/home/person/.local/bin", "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}

	spec := claudecode.Claude("/home/person")
	if !slices.Equal(spec.Folders, want) || spec.Name != "claude" ||
		spec.Oldest != "v2.1.346" || spec.Before != "v2.2.0" {
		t.Fatalf("bad spec: %+v", spec)
	}

	empty, rel := claudecode.Claude("").Folders, claudecode.Claude("rel").Folders
	if !slices.Equal(empty, want[1:]) || !slices.Equal(rel, want[1:]) {
		t.Fatal("invalid home kept")
	}
}

type createCase struct {
	name, answer string
	cancel, hint bool
	showFail     bool
	timeout      bool
	code         port.SecretCode
}

//nolint:paralleltest // Captures slog default logger.
func TestCreate(t *testing.T) {
	logs, token, apiKey := captureLogs(t), testToken(), testPrefix+"api03-not-a-real-key"
	missing := claudecode.Claude(t.TempDir())
	missing.Folders = []string{t.TempDir()}
	provider := claudecode.New(missing)

	for _, tc := range []createCase{ //nolint:varnamelen // Short table loop var.
		{"good", token, false, false, false, false, ""},
		{"whitespace", " \t" + token + "\n ", false, false, false, false, ""},
		{"api key", apiKey, false, true, false, false, port.SecretValueInvalid},
		{"empty", "", false, false, false, false, port.SecretValueInvalid},
		{"cancel", "", true, false, false, false, port.SecretCancelled},
		{"timeout", "", false, false, false, true, port.SecretTimeout},
		{"show error", "", false, false, true, false, port.SecretInternal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runCreateCase(t, provider, logs, token, apiKey, tc)
		})
	}
}

func runCreateCase(
	t *testing.T, provider *claudecode.Provider, logs *bytes.Buffer,
	token, apiKey string, tc createCase, //nolint:varnamelen // Short case parameter.
) {
	t.Helper()

	var person fakePerson

	person.answer = port.NewSecretValue([]byte(tc.answer))

	reqCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if tc.cancel {
		cancel()

		person.askErr = context.Canceled
	}

	if tc.timeout {
		var stop context.CancelFunc

		reqCtx, stop = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
		defer stop()

		person.askErr = context.DeadlineExceeded
	}

	if tc.showFail {
		person.showErr = errors.New("show failed") //nolint:err113 // Test sentinel.
	}

	var opts port.SecretOptions

	opts.Browser = true
	before := time.Now().UTC()

	res, err := safego.Run(t.Context(), func(_ context.Context) (port.SecretResult, error) {
		return provider.Create(reqCtx, "", &person, opts)
	})
	after := time.Now().UTC()

	requireCode(t, err, tc.code, token, apiKey)
	noLeak(t, fmt.Sprintf("%v %s", res.Value, logs.String()), token, apiKey)
	assertCreateOutcome(t, &person, res, err, tc, token, before, after)
}

func assertCreateOutcome(
	t *testing.T, person *fakePerson, res port.SecretResult, err error,
	tc createCase, token string, //nolint:varnamelen // Short case parameter.
	before, after time.Time,
) {
	t.Helper()

	if tc.showFail {
		return
	}

	if person.asks != 1 || !person.question.Hidden || len(person.shown) != 1 ||
		person.shown[0] != "Run this on a computer with a browser: claude setup-token" {
		t.Fatalf("bad interaction: %d %+v %v", person.asks, person.question, person.shown)
	}

	if tc.hint && !strings.Contains(err.Error(), "anthropic-api-key") {
		t.Fatalf("missing hint: %v", err)
	}

	if tc.code == "" {
		assertCreatedToken(t, res, token, before, after)
	}
}

func assertCreatedToken(
	t *testing.T, res port.SecretResult, token string, before, after time.Time,
) {
	t.Helper()

	var noAccount port.SecretAccount

	year := 365 * 24 * time.Hour
	if string(res.Value.Reveal()) != token || res.Account != noAccount ||
		res.Expires.Before(before.Add(year)) || res.Expires.After(after.Add(year)) {
		t.Fatal("bad result")
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	provider := claudecode.New(claudecode.Claude(t.TempDir()))
	_, err := provider.Check(t.Context(), t.TempDir(), port.NewSecretValue([]byte(testToken())))
	requireCode(t, err, port.SecretCheckFailed, testToken())
}
