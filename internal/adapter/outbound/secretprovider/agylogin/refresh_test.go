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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	signInFile        = ".gemini/antigravity-cli/antigravity-oauth-token"
	unifiedSignInFile = signInFile + "-unified"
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
			`"auth_method":"oauth","unified":true,"id_token_email":"agent@example.com",`+
			`"tier_display_name":"Pro","pad":%q}`,
			access, marker+"-refresh", expiry.Format(time.RFC3339Nano), pad)
	}

	return file(strings.Repeat("x", max(0, size-len(file("")))))
}

// after is what the stand-in for agy leaves behind.
type after struct {
	kind, content string
	status        int
	writeOld      bool
	// renewed is the end of the new sign-in, or zero if the file holds none.
	renewed time.Time
}

func draw(gen *rapid.T) after {
	access := rapid.SampledFrom([]string{oldToken, newToken}).Draw(gen, "access")
	later := rapid.SampledFrom([]time.Duration{
		-time.Hour, -time.Nanosecond, 0, time.Nanosecond, time.Hour,
	}).Draw(gen, "later")
	size := rapid.SampledFrom([]int{0, limit, limit + 1, 2 * limit}).Draw(gen, "size")
	expiry := oldExpiry().Add(later)
	out := after{
		kind: rapid.SampledFrom([]string{
			kindNew, kindKeep, kindRemove, kindCut, kindBytes,
		}).Draw(gen, "kind"),
		content:  signIn(access, expiry, size),
		status:   rapid.SampledFrom([]int{0, 1, 137}).Draw(gen, "status"),
		writeOld: rapid.Bool().Draw(gen, "writeOld"),
		renewed:  time.Time{},
	}

	switch out.kind {
	case kindNew:
		if access != oldToken && later > 0 && size <= limit {
			out.renewed = expiry
		}
	case kindCut:
		out.content = out.content[:rapid.IntRange(0, len(out.content)-1).Draw(gen, "cut")]
	case kindBytes:
		out.content = string(rapid.SliceOf(rapid.Byte()).Draw(gen, "bytes"))
	}

	return out
}

//nolint:paralleltest // Captures slog default logger.
func TestRefresh(t *testing.T) {
	provider, logs, root := fakeProvider(t), captureLogs(t), t.TempDir()
	old, runs := signIn(oldToken, oldExpiry(), 0), 0

	rapid.Check(t, func(test *rapid.T) {
		runs++
		home, left := filepath.Join(root, strconv.Itoa(runs)), draw(test)
		leave(test, home, left)

		result, err := provider.Refresh(test.Context(), home, port.NewSecretValue([]byte(old)))
		verify(test, left, result, err)
		noLeak(test, logs, err, result)

		if read(home, "seen") != old || read(home, "seen-unified") != old ||
			read(home, "args") != "models\n" {
			test.Fatalf("agy got %q, %q, and %q", read(home, "seen"), read(home, "seen-unified"),
				read(home, "args"))
		}
	})

	// The fixed case: a new sign-in in the unified file counts if agy then fails.
	home, end := t.TempDir(), oldExpiry().Add(time.Hour)
	left := after{kindNew, signIn(newToken, end, limit), 1, false, end}
	leave(t, home, left)
	result, err := provider.Refresh(t.Context(), home, port.NewSecretValue([]byte(old)))
	verify(t, left, result, err)
	noLeak(t, logs, err, result)
}

type fataler interface {
	Helper()
	Fatal(args ...any)
	Fatalf(format string, args ...any)
}

func leave(test fataler, home string, left after) {
	test.Helper()
	write(test, home, "status", strconv.Itoa(left.status))

	if left.writeOld {
		write(test, home, "write-old", "1")
	}

	switch left.kind {
	case kindKeep:
	case kindRemove:
		write(test, home, "remove", "1")
	default:
		write(test, home, "after", left.content)
	}
}

func verify(test fataler, left after, result port.SecretResult, err error) {
	test.Helper()

	got := string(result.Value.Reveal())

	if left.renewed.IsZero() {
		requireCode(test, err, port.SecretToolFailed)

		if got != "" || !result.AccessExpires.IsZero() {
			test.Fatalf("%s: returned a sign-in", left.kind)
		}

		return
	}

	if err != nil || got != left.content || !result.AccessExpires.Equal(left.renewed) ||
		!result.Expires.IsZero() {
		test.Fatalf("lost the new sign-in: %v, ends %s", err, result.AccessExpires)
	}
}

func TestRefreshRun(t *testing.T) {
	t.Setenv("AFAKT_PRIVATE", "private")

	home, old := t.TempDir(), signIn(oldToken, oldExpiry(), 0)
	_, err := fakeProvider(t).Refresh(t.Context(), home, port.NewSecretValue([]byte(old)))
	requireCode(t, err, port.SecretToolFailed)

	var names []string

	env, shells := read(home, "env"), []string{"PWD", "OLDPWD", "SHLVL", "_"}
	for line := range strings.Lines(env) {
		if name, _, _ := strings.Cut(line, "="); !slices.Contains(shells, name) {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	if !slices.Equal(names, []string{
		"AGY_CLI_DISABLE_AUTO_UPDATE", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE",
		"AGY_UNIFIED_LOGIN", "HOME", "LANG", "PATH", "TMPDIR",
	}) || !strings.Contains(env, "AGY_CLI_DISABLE_AUTO_UPDATE=true\n") ||
		!strings.Contains(env, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true\n") ||
		!strings.Contains(env, "AGY_UNIFIED_LOGIN=0\n") ||
		!strings.Contains(env, "HOME="+home+"\n") {
		t.Fatalf("environment: %q", env)
	}

	modes := regexp.MustCompile(`^(drwx------.*\n){2}(-rw-------.*\n){2}$`)
	if !modes.MatchString(read(home, "modes")) {
		t.Fatalf("modes: %q", read(home, "modes"))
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
		{unifiedSignInFile, "keep", old, port.SecretToolFailed},
		{".gemini", "a file", old, port.SecretToolFailed},
		{"version", "1.6.3", old, port.SecretToolUntested},
		{"version", "2.0.0", old, port.SecretToolUntested},
	} {
		home := t.TempDir()
		write(t, home, tc.file, tc.content)

		result, err := provider.Refresh(t.Context(), home, port.NewSecretValue([]byte(tc.value)))
		requireCode(t, err, tc.code)
		noLeak(t, logs, err, result)

		if read(home, "args") != "" || read(home, tc.file) != tc.content ||
			(tc.file == unifiedSignInFile && read(home, signInFile) != "") {
			t.Fatalf("%s: agy ran, or a file changed or remained", tc.content)
		}
	}
}

// A hung agy is ended before the caller's time is up, so what it wrote isn't lost.
func TestRefreshEnds(t *testing.T) {
	t.Parallel()

	provider, old := fakeProvider(t), signIn(oldToken, oldExpiry(), 0)
	fresh := oldExpiry().Add(time.Hour)

	for _, left := range []after{
		{kindKeep, "", 0, false, time.Time{}},
		{kindNew, signIn(newToken, fresh, 0), 0, false, fresh},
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

// When both files hold a renewed sign-in, Refresh takes the one with the later expiry
// and prefers the unified file on a tie.
func TestRefreshPicksNewer(t *testing.T) {
	t.Parallel()

	provider, old := fakeProvider(t), signIn(oldToken, oldExpiry(), 0)
	earlier, later := oldExpiry().Add(time.Minute), oldExpiry().Add(time.Hour)

	for _, pair := range []struct {
		name, unified, legacy string
		want                  string
		wantExpiry            time.Time
	}{
		{
			"old newer", signIn(newToken+"-u", earlier, 0), signIn(newToken+"-o", later, 0),
			signIn(newToken+"-o", later, 0), later,
		},
		{
			"unified newer", signIn(newToken+"-u", later, 0), signIn(newToken+"-o", earlier, 0),
			signIn(newToken+"-u", later, 0), later,
		},
		{
			"tie prefers unified", signIn(newToken+"-u", later, 0), signIn(newToken+"-o", later, 0),
			signIn(newToken+"-u", later, 0), later,
		},
	} {
		home := t.TempDir()
		write(t, home, "after", pair.unified)
		write(t, home, "after-old", pair.legacy)

		result, err := provider.Refresh(t.Context(), home, port.NewSecretValue([]byte(old)))
		verify(t, after{kindNew, pair.want, 0, false, pair.wantExpiry}, result, err)
	}
}

func TestAgy(t *testing.T) {
	t.Parallel()

	want := []string{"/home/person/.local/bin", "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	if got := agylogin.Agy("/home/person").Folders; !slices.Equal(got, want) {
		t.Fatalf("folders: %q", got)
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

func write(test fataler, home, name, content string) {
	test.Helper()

	path := filepath.Join(home, name)
	err := os.MkdirAll(filepath.Dir(path), 0o700)

	err = errors.Join(err, os.WriteFile(path, []byte(content), 0o600))
	if err != nil {
		test.Fatal(err)
	}
}

// read returns nothing for a missing file.
func read(home, name string) string {
	data, _ := os.ReadFile(filepath.Join(home, name)) //nolint:gosec // Inside the test's folder.

	return string(data)
}
