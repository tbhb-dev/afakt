// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const testPrefix = "sk-ant-"

func testToken() string { return testPrefix + "oat01-" + strings.Repeat("a", 40) }

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	return &buf
}

func requireCode(t *testing.T, err error, code secret.Code, secrets ...string) {
	t.Helper()

	if code == "" {
		if err != nil {
			t.Fatal(err)
		}

		return
	}

	got, ok := errors.AsType[*secret.Error](err)
	if !ok || got.Code != code {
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

//nolint:paralleltest // Captures slog default logger.
func TestClean(t *testing.T) {
	logs, token, apiKey := captureLogs(t), testToken(), testPrefix+"api03-not-a-real-key"
	provider := claudecode.New(claudecode.Claude(""))

	for name, test := range map[string]struct {
		given string
		code  secret.Code
	}{
		"good":       {token, ""},
		"whitespace": {" \t" + token + "\n ", ""},
		"api key":    {apiKey, secret.ValueInvalid},
		"empty":      {"", secret.ValueInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			before := time.Now().UTC()
			result, err := provider.Clean(port.NewSecretValue([]byte(test.given)))
			after := time.Now().UTC()

			requireCode(t, err, test.code, token, apiKey)
			noLeak(t, fmt.Sprintf("%v %s", result.Value, logs.String()), token, apiKey)

			if test.code == "" {
				assertCleanToken(t, result, token, before, after)
			}
		})
	}
}

func assertCleanToken(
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
