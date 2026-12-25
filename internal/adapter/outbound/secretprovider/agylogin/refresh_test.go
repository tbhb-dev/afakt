// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agylogin_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/domain/port"
	"pgregory.net/rapid"
)

const (
	signInFile = ".gemini/antigravity-cli/antigravity-oauth-token"
	// Each token has the marker, so a search for it finds any part that names a token.
	marker              = "made-up-7f3a"
	oldToken, newToken  = marker + "-old", marker + "-new"
	limit               = 32 << 10
	kindNew, kindKeep   = "new", "keep"
	kindRemove, kindCut = "remove", "cut"
	kindBytes           = "bytes"
)

func oldExpiry() time.Time { return time.Date(2026, 12, 25, 16, 34, 31, 990e6, time.UTC) }

// signIn is agy's file, padded to size bytes if that's longer.
func signIn(access string, expiry time.Time, size int) string {
	file := func(pad string) string {
		return fmt.Sprintf(`{"token":{"access_token":%q,"refresh_token":%q,"expiry":%q},`+
			`"pad":%q}`, access, marker+"-refresh", expiry.Format(time.RFC3339Nano), pad)
	}

	return file(strings.Repeat("x", max(0, size-len(file("")))))
}

// after is what the stand-in for agy leaves behind.
type after struct {
	kind, content string
	status        int
	// renewed is the end of the new sign-in, or zero if the file holds none.
	renewed time.Time
}

func draw(t *rapid.T) after {
	access := rapid.SampledFrom([]string{oldToken, newToken}).Draw(t, "access")
	later := rapid.SampledFrom([]time.Duration{
		-time.Hour, -time.Nanosecond, 0, time.Nanosecond, time.Hour,
	}).Draw(t, "later")
	size := rapid.SampledFrom([]int{0, limit, limit + 1, 2 * limit}).Draw(t, "size")
	expiry := oldExpiry().Add(later)
	out := after{
		kind: rapid.SampledFrom([]string{
			kindNew, kindKeep, kindRemove, kindCut, kindBytes,
		}).Draw(t, "kind"),
		content: signIn(access, expiry, size),
		status:  rapid.SampledFrom([]int{0, 1, 137}).Draw(t, "status"),
		renewed: time.Time{},
	}

	switch out.kind {
	case kindNew:
		if access != oldToken && later > 0 && size <= limit {
			out.renewed = expiry
		}
	case kindCut:
		out.content = out.content[:rapid.IntRange(0, len(out.content)-1).Draw(t, "cut")]
	case kindBytes:
		out.content = string(rapid.SliceOf(rapid.Byte()).Draw(t, "bytes"))
	}

	return out
}

//nolint:paralleltest // Captures slog default logger.
func TestRefresh(t *testing.T) {
	provider, logs, root := fakeProvider(t), captureLogs(t), t.TempDir()
	old := signIn(oldToken, oldExpiry(), 0)

	rapid.Check(t, func(t *rapid.T) {
		home, err := os.MkdirTemp(root, "home-*")
		if err != nil {
			t.Fatal(err)
		}

		left := draw(t)
		leave(t, home, left)

		result, err := provider.Refresh(t.Context(), home, port.NewSecretValue([]byte(old)))
		verify(t, left, result, err)
		noLeak(t, logs, err, result)

		if read(home, "seen") != old || read(home, "args") != "models\n" {
			t.Fatalf("agy got %q and %q", read(home, "seen"), read(home, "args"))
		}
	})

	// The fixed cases: a new sign-in counts if agy then fails.
	for _, status := range []int{0, 1} {
		home, fresh := t.TempDir(), signIn(newToken, oldExpiry().Add(time.Hour), limit)
		left := after{kindNew, fresh, status, oldExpiry().Add(time.Hour)}
		leave(t, home, left)
		result, err := provider.Refresh(t.Context(), home, port.NewSecretValue([]byte(old)))
		verify(t, left, result, err)
		noLeak(t, logs, err, result)
	}
}

type fataler interface {
	Helper()
	Fatal(args ...any)
	Fatalf(format string, args ...any)
}

func leave(t fataler, home string, left after) {
	t.Helper()
	write(t, home, "status", strconv.Itoa(left.status))

	switch left.kind {
	case kindKeep:
	case kindRemove:
		write(t, home, "remove", "1")
	default:
		write(t, home, "after", left.content)
	}
}

func verify(t fataler, left after, result port.SecretResult, err error) {
	t.Helper()

	got := string(result.Value.Reveal())

	if left.renewed.IsZero() {
		requireCode(t, err, port.SecretToolFailed)

		if got != "" || !result.AccessExpires.IsZero() {
			t.Fatalf("%s: returned a sign-in", left.kind)
		}

		return
	}

	if err != nil || got != left.content || !result.AccessExpires.Equal(left.renewed) ||
		!result.Expires.IsZero() {
		t.Fatalf("lost the new sign-in: %v, ends %s", err, result.AccessExpires)
	}
}

func TestRefreshRun(t *testing.T) {
	t.Setenv("AFAKT_PRIVATE", "private")

	home, old := t.TempDir(), signIn(oldToken, oldExpiry(), 0)
	_, err := fakeProvider(t).Refresh(t.Context(), home, port.NewSecretValue([]byte(old)))
	requireCode(t, err, port.SecretToolFailed)

	var names []string

	for line := range strings.Lines(read(home, "env")) {
		name, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")

		switch name {
		case "PWD", "OLDPWD", "SHLVL", "_": // The shell of the stand-in adds these.
		case "HOME":
			names = append(names, name+"="+strings.TrimPrefix(value, home))
		case "AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "AGY_CLI_DISABLE_AUTO_UPDATE":
			names = append(names, name+"="+value)
		default:
			names = append(names, name)
		}
	}

	slices.Sort(names)

	if !slices.Equal(names, []string{
		"AGY_CLI_DISABLE_AUTO_UPDATE=true", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true",
		"HOME=", "LANG", "PATH", "TMPDIR",
	}) {
		t.Fatalf("environment: %q", names)
	}

	modes := slices.Collect(strings.Lines(read(home, "modes")))
	if len(modes) != 3 || !strings.HasPrefix(modes[0], "drwx------") ||
		!strings.HasPrefix(modes[1], "drwx------") || !strings.HasPrefix(modes[2], "-rw-------") {
		t.Fatalf("modes: %q", modes)
	}
}

//nolint:paralleltest // Captures slog default logger.
func TestRefreshRefuses(t *testing.T) {
	provider, logs := fakeProvider(t), captureLogs(t)
	old := signIn(oldToken, oldExpiry(), 0)

	for _, tc := range []struct { //nolint:varnamelen // Short table loop var.
		file, content, value string
		code                 port.SecretCode
	}{
		{"unused", "", "{" + marker, port.SecretValueInvalid},
		{signInFile, "keep", old, port.SecretToolFailed},
		{".gemini", "a file", old, port.SecretToolFailed},
		{"version", "1.6.3", old, port.SecretToolUntested},
		{"version", "2.0.0", old, port.SecretToolUntested},
	} {
		home := t.TempDir()
		write(t, home, tc.file, tc.content)

		result, err := provider.Refresh(t.Context(), home, port.NewSecretValue([]byte(tc.value)))
		requireCode(t, err, tc.code)
		noLeak(t, logs, err, result)

		if read(home, "args") != "" || read(home, tc.file) != tc.content {
			t.Fatalf("%s: agy ran, or the file changed", tc.content)
		}
	}
}

// A hung agy is ended before the caller's time is up, so what it wrote isn't lost.
func TestRefreshEnds(t *testing.T) {
	t.Parallel()

	provider, old := fakeProvider(t), signIn(oldToken, oldExpiry(), 0)
	fresh := oldExpiry().Add(time.Hour)

	for _, left := range []after{
		{kindKeep, "", 0, time.Time{}},
		{kindNew, signIn(newToken, fresh, 0), 0, fresh},
	} {
		home := t.TempDir()
		write(t, home, "sleep", "1")
		leave(t, home, left)

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		result, err := provider.Refresh(ctx, home, port.NewSecretValue([]byte(old)))

		if ctx.Err() != nil || read(home, "args") == "" {
			t.Fatalf("%s: agy didn't run, or Refresh took all the time", left.kind)
		}

		verify(t, left, result, err)
	}
}

func TestAgy(t *testing.T) {
	t.Parallel()

	spec, system := agylogin.Agy("/home/person"), agylogin.Agy("")
	folders := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}

	if spec.Name != "agy" || spec.Oldest != "v1.6.4" || spec.Before != "v2.0.0" ||
		!slices.Equal(system.Folders, folders) ||
		!slices.Equal(spec.Folders, append([]string{"/home/person/.local/bin"}, folders...)) ||
		spec.Requirement != `anchor apple generic and certificate leaf[subject.OU] = `+
			`"EQHXZ8M8AV" and identifier "cli"` {
		t.Fatalf("%+v", spec)
	}
}

// fakeProvider uses testdata/agy.sh, which reads what to do from its home and records
// there what it got.
func fakeProvider(t *testing.T) *agylogin.Provider {
	t.Helper()

	path := filepath.Join(t.TempDir(), "agy")
	script, err := os.ReadFile("testdata/agy.sh")
	//nolint:gosec // The made-up tool has to be executable.
	err = errors.Join(err, os.WriteFile(path, script, 0o700))
	if err != nil {
		t.Fatal(err)
	}

	vendor := agylogin.Agy("")
	vendor.Folders, vendor.Requirement = []string{filepath.Dir(path)}, ""

	return agylogin.New(vendor)
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &logs
}

func noLeak(t fataler, logs *bytes.Buffer, err error, result port.SecretResult) {
	t.Helper()

	out := fmt.Sprintf("%v %+v %#v %s", err, result, result, logs)
	if strings.Contains(out, marker) {
		t.Fatalf("output holds a part of the sign-in: %s", out)
	}
}

func requireCode(t fataler, err error, code port.SecretCode) {
	t.Helper()

	failed, ok := errors.AsType[*port.SecretError](err)
	if !ok || failed.Code != code || strings.Contains(err.Error(), marker) {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func write(t fataler, home, name, content string) {
	t.Helper()

	path := filepath.Join(home, name)
	err := os.MkdirAll(filepath.Dir(path), 0o700)

	err = errors.Join(err, os.WriteFile(path, []byte(content), 0o600))
	if err != nil {
		t.Fatal(err)
	}
}

// read returns nothing for a missing file.
func read(home, name string) string {
	data, _ := os.ReadFile(filepath.Join(home, name)) //nolint:gosec // Inside the test's folder.

	return string(data)
}
