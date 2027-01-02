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

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/claudecode"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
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

func requireCode(t *testing.T, err error, code secrets.Code, private ...string) {
	t.Helper()

	if code == "" {
		if err != nil {
			t.Fatal(err)
		}

		return
	}

	got, ok := errors.AsType[*secrets.Error](err)
	if !ok || got.Code != code {
		t.Fatalf("want %q, got %v", code, err)
	}

	noLeak(t, fmt.Sprintf("%v %+v %#v", err, err, err), private...)
}

func noLeak(t *testing.T, text string, private ...string) {
	t.Helper()

	for _, secret := range private {
		if secret != "" && strings.Contains(text, secret) {
			t.Fatal("leaked sensitive text")
		}
	}
}

func TestClaudeSpec(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	want, system := vendortool.InstallFolders(home), vendortool.InstallFolders("")

	spec := claudecode.Claude(home)
	if !slices.Equal(spec.Folders, want) || spec.Name != "claude" ||
		spec.Oldest != "v2.1.346" || spec.Before != "v2.2.0" {
		t.Fatalf("bad spec: %+v", spec)
	}

	empty, rel := claudecode.Claude("").Folders, claudecode.Claude("rel").Folders
	if !slices.Equal(empty, system) || !slices.Equal(rel, system) || slices.Equal(want, system) {
		t.Fatal("invalid home kept")
	}
}

//nolint:paralleltest // Captures slog default logger.
func TestComplete(t *testing.T) {
	logs, token, apiKey := captureLogs(t), testToken(), testPrefix+"api03-not-a-real-key"
	provider := claudecode.New(claudecode.Claude(""))

	for name, test := range map[string]struct {
		given string
		code  secrets.Code
	}{
		"good":       {token, ""},
		"whitespace": {" \t" + token + "\n ", ""},
		"api key":    {apiKey, secrets.ValueInvalid},
		"empty":      {"", secrets.ValueInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			before := time.Now().UTC()
			result, err := provider.Complete(secrets.TextData("token", test.given))
			after := time.Now().UTC()

			requireCode(t, err, test.code, token, apiKey)
			noLeak(t, fmt.Sprintf("%v %s", result.Data, logs.String()), token, apiKey)

			if test.code == "" {
				assertCleanToken(t, result, token, before, after)
			}
		})
	}
}

func assertCleanToken(
	t *testing.T, res secrets.Result, token string, before, after time.Time,
) {
	t.Helper()

	var noAccount secrets.Account

	year := 365 * 24 * time.Hour
	if res.Data.Text("token") != token || res.Account != noAccount ||
		res.Expires.Before(before.Add(year)) || res.Expires.After(after.Add(year)) {
		t.Fatal("bad result")
	}
}
