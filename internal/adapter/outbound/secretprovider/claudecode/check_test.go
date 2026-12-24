// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const (
	okLine      = `{"type":"result","is_error":false,"num_turns":1}` + "\n"
	settingsRel = "config/settings.json"
)

func fakeProvider(t *testing.T) *claudecode.Provider {
	t.Helper()
	src, err := os.ReadFile("testdata/claude.sh")
	bin := t.TempDir()
	//nolint:gosec // Test fixture executable copied to private temp dir.
	if err == nil {
		err = os.WriteFile(filepath.Join(bin, "claude"), src, 0o700)
	}
	if err != nil {
		t.Fatal(err)
	}
	v := claudecode.Claude("")
	v.Folders, v.Requirement = []string{bin}, ""

	return claudecode.New(v)
}

func runCheck(t *testing.T, ctx context.Context, p *claudecode.Provider, home, tok, out string, st int) error {
	t.Helper()
	mustWrite(t, home, "out", out)
	mustWrite(t, home, "status", strconv.Itoa(st))
	_, err := safego.Run(t.Context(), func(_ context.Context) (port.SecretAccount, error) {
		return p.Check(ctx, home, port.NewSecretValue([]byte(tok)))
	})

	return err
}

func errOut(cat, st string) string {
	if st != "" {
		st = `,"api_error_status":` + st
	}

	return fmt.Sprintf(`{"type":"assistant","error":%q}`+"\n"+`{"type":"result","is_error":true,"num_turns":1%s}`, cat, st)
}

//nolint:paralleltest // Captures slog default logger.
func TestCheckResults(t *testing.T) {
	p, logs, tok := fakeProvider(t), captureLogs(t), testToken()
	ref, fail := port.SecretValueRefused, port.SecretCheckFailed
	for _, tc := range []struct { //nolint:varnamelen // Short table loop var.
		n, o string
		s    int
		c    port.SecretCode
	}{
		{"ok", okLine, 0, ""},
		{"ok null", `{"type":"result","is_error":false,"num_turns":1,"api_error_status":null}`, 0, ""},
		{"429", errOut("rate_limit", "429"), 1, ""},
		{"auth 401", errOut("authentication_failed", "401"), 1, ref},
		{"auth 403", errOut("authentication_failed", "403"), 1, ref},
		{"org 401", errOut("oauth_org_not_allowed", "401"), 1, ref},
		{"hold 403", errOut("account_on_hold", "403"), 1, ref},
		{"auth no st", errOut("authentication_failed", ""), 1, fail},
		{"auth null", errOut("authentication_failed", "null"), 1, fail},
		{"rl 500", errOut("rate_limit", "500"), 1, fail},
		{"bill 402", errOut("billing_error", "402"), 1, fail},
		{"other 401", errOut("other", "401"), 1, fail},
		{"conflict", `{"type":"assistant","error":"rate_limit"}` + "\n" + errOut("authentication_failed", "401"), 1, fail},
		{"asst ok", `{"type":"assistant","error":"authentication_failed"}` + "\n" + okLine, 0, fail},
		{"nonzero", okLine, 1, fail},
		{"ok 500", `{"type":"result","is_error":false,"num_turns":1,"api_error_status":500}`, 0, fail},
		{"0 turns", `{"type":"result","is_error":false,"num_turns":0}`, 0, fail},
		{"no is_err", `{"type":"result","num_turns":1}`, 0, fail},
		{"null err", `{"type":"result","is_error":null,"num_turns":1}`, 0, fail},
		{"dup", okLine + okLine, 0, fail},
		{"trailing", okLine + `{` + tok, 0, fail},
		{"trunc", `{"type":"result","is_err` + tok, 0, fail},
		{"array", `[]`, 0, fail},
		{"empty", "", 0, fail},
	} {
		t.Run(tc.n, func(t *testing.T) {
			home := t.TempDir()
			requireCode(t, runCheck(t, t.Context(), p, home, tok, tc.o, tc.s), tc.c, tok)
			noLeak(t, logs.String(), tok)
			assertAbsent(t, home, settingsRel)
		})
	}
}

//nolint:paralleltest // Captures slog default logger.
func TestCheckGuards(t *testing.T) {
	logs, tok, p := captureLogs(t), testToken(), fakeProvider(t)
	h := t.TempDir()
	requireCode(t, runCheck(t, t.Context(), p, h, tok, okLine, 0), "", tok)
	assertObserved(t, h, tok)
	assertAbsent(t, h, settingsRel)

	h = t.TempDir()
	requireCode(t, runCheck(t, t.Context(), p, h, "bad", okLine, 0), port.SecretValueInvalid, "bad")
	assertAbsent(t, h, "config", "ran")

	h = t.TempDir()
	mustWrite(t, h, settingsRel, "keep")
	requireCode(t, runCheck(t, t.Context(), p, h, tok, okLine, 0), port.SecretCheckFailed, tok)
	if mustRead(t, h, settingsRel) != "keep" {
		t.Fatal("overwritten")
	}
	assertAbsent(t, h, "ran")

	m := claudecode.Claude("")
	m.Folders = []string{t.TempDir()}
	_, err := claudecode.New(m).Check(t.Context(), t.TempDir(), port.NewSecretValue([]byte(tok)))
	requireCode(t, err, port.SecretToolMissing, tok)

	h = t.TempDir()
	mustWrite(t, h, "version", "1.0.0 (Claude Code)\n")
	requireCode(t, runCheck(t, t.Context(), p, h, tok, okLine, 0), port.SecretToolUntested, tok)

	h = t.TempDir()
	mustWrite(t, h, "block-work", "1")
	requireCode(t, runCheck(t, t.Context(), p, h, tok, okLine, 0), port.SecretCheckFailed, tok)
	assertAbsent(t, h, settingsRel)

	for _, code := range []port.SecretCode{port.SecretCancelled, port.SecretTimeout} {
		h = t.TempDir()
		mustWrite(t, h, "sleep", "1")
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		if code == port.SecretCancelled {
			cancel()
		}
		requireCode(t, runCheck(t, ctx, p, h, tok, okLine, 0), code, tok)
		cancel()
		assertAbsent(t, h, settingsRel)
	}
	noLeak(t, logs.String(), tok)
}

func assertObserved(t *testing.T, home, tok string) {
	t.Helper()
	info, err := os.Stat(filepath.Join(home, "config"))
	if err != nil || info.Mode().Perm() != 0o700 || !strings.HasPrefix(mustRead(t, home, "seen-mode"), "-rw-------") {
		t.Fatal("bad permissions")
	}
	var payload struct{ Env map[string]string }
	if json.Unmarshal([]byte(mustRead(t, home, "seen-settings.json")), &payload) != nil ||
		payload.Env["CLAUDE_CODE_OAUTH_TOKEN"] != tok {
		t.Fatal("bad settings payload")
	}
	env := mustRead(t, home, "env")
	noLeak(t, mustRead(t, home, "args")+"\n"+env, tok, "--bare", "CLAUDE_CODE_OAUTH_TOKEN")
	for _, w := range []string{
		"CLAUDE_CONFIG_DIR=" + filepath.Join(home, "config"), "CLAUDE_CODE_TMPDIR=" + filepath.Join(home, "tmp"),
		"DISABLE_UPDATES=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"CLAUDE_CODE_MAX_RETRIES=2", "API_TIMEOUT_MS=30000",
	} {
		if !strings.Contains(env, w) {
			t.Fatalf("missing env %q", w)
		}
	}
}

func assertAbsent(t *testing.T, home string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		if _, err := os.Stat(filepath.Join(home, rel)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s: %v", rel, err)
		}
	}
}

func mustWrite(t *testing.T, home, rel, content string) {
	t.Helper()
	path := filepath.Join(home, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, home, rel string) string {
	t.Helper()
	//nolint:gosec // Reads test fixture output inside temp dir.
	data, err := os.ReadFile(filepath.Join(home, rel))
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}
