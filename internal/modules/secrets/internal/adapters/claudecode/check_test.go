// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/claudecode"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/safego"
	testkit "go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	okLine   = `{"type":"result","is_error":false,"num_turns":1}` + "\n"
	apiCode  = `,"api_error_status":`
	settings = "config/settings.json"
)

// failed is what claude prints for a failed request.
func failed(category, status string) string {
	return `{"type":"assistant","error":"` + category + `"}` + "\n" +
		`{"type":"result","is_error":true,"num_turns":1` + status + "}\n"
}

//nolint:paralleltest // Captures slog default logger.
func TestCheckAnswers(t *testing.T) {
	provider, logs, token := fakeProvider(t), captureLogs(t), testToken()
	refused, undecided := secrets.ValueRefused, secrets.CheckFailed
	other := `{"type":"assistant","error":"other"}` + "\n"

	for _, tc := range []struct { //nolint:varnamelen // Short table loop var.
		name, out string
		status    int
		code      secrets.Code
	}{
		{"accepted", okLine, 0, ""},
		{"null status", strings.Replace(okLine, "}", apiCode+"null}", 1), 0, ""},
		{"other message", `{"type":"system","error":{},"num_turns":""}` + "\n" + okLine, 0, ""},
		{"quota", failed("rate_limit", apiCode+"429"), 1, ""},
		{"refused 401", failed("authentication_failed", apiCode+"401"), 1, refused},
		{"refused 403", failed("authentication_failed", apiCode+"403"), 1, refused},
		{"organization", failed("oauth_org_not_allowed", apiCode+"401"), 1, refused},
		{"on hold", failed("account_on_hold", apiCode+"403"), 1, refused},
		{"refused, no status", failed("authentication_failed", ""), 1, undecided},
		{"refused, null status", failed("authentication_failed", apiCode+"null"), 1, undecided},
		{"quota, 500", failed("rate_limit", apiCode+"500"), 1, undecided},
		{"billing", failed("billing_error", apiCode+"402"), 1, undecided},
		{"other error", failed("other", apiCode+"401"), 1, undecided},
		{"two errors", other + failed("account_on_hold", apiCode+"403"), 1, undecided},
		{"error and success", other + okLine, 0, undecided},
		{"exit status", okLine, 1, undecided},
		{"success, 500", strings.Replace(okLine, "}", apiCode+"500}", 1), 0, undecided},
		{"no turns", strings.Replace(okLine, "1", "0", 1), 0, undecided},
		{"no is_error", `{"type":"result","num_turns":1}`, 0, undecided},
		{"null is_error", strings.Replace(okLine, "false", "null", 1), 0, undecided},
		{"two results", okLine + okLine, 0, undecided},
		{"malformed end", okLine + "{" + token, 0, undecided},
		{"cut off", `{"type":"result","is_err` + token, 0, undecided},
		{"not an object", "null", 0, undecided},
		{"no output", "", 0, undecided},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			write(t, home, "out", tc.out)
			write(t, home, "status", strconv.Itoa(tc.status))
			requireCode(t, check(t.Context(), provider, home, token), tc.code, token)
			noLeak(t, logs.String(), token)

			if read(home, "ran") == "" || read(home, settings) != "" {
				t.Fatal("claude did not run, or its settings are left")
			}
		})
	}
}

//nolint:paralleltest // Captures slog default logger.
func TestCheckStops(t *testing.T) {
	provider, logs, token := fakeProvider(t), captureLogs(t), testToken()

	for _, testCase := range []struct {
		file, content, token string
		code                 secrets.Code
	}{
		{"unused", "", "bad-token", secrets.ValueInvalid},
		{settings, "keep", token, secrets.CheckFailed},
		{"config/other", "keep", token, secrets.CheckFailed},
		{"version", "1.0.0 (Claude Code)", token, secrets.ToolUntested},
		{"block-work", "1", token, secrets.CheckFailed},
	} {
		home := t.TempDir()
		write(t, home, testCase.file, testCase.content)
		requireCode(
			t,
			check(t.Context(), provider, home, testCase.token),
			testCase.code,
			testCase.token,
		)
		noLeak(t, logs.String(), testCase.token)

		_, err := os.Stat(filepath.Join(home, "work"))
		if read(home, "ran") != "" || read(home, testCase.file) != testCase.content ||
			testCase.file != settings && read(home, settings) != "" ||
			testCase.code == secrets.ValueInvalid && err == nil {
			t.Fatalf("%s: a tool ran, or files changed", testCase.file)
		}
	}

	missing := claudecode.Claude("")
	missing.Folders = []string{t.TempDir()}
	err := check(t.Context(), claudecode.New(missing), t.TempDir(), token)
	requireCode(t, err, secrets.ToolMissing, token)
}

//nolint:paralleltest // Captures slog default logger.
func TestCheckEnds(t *testing.T) {
	provider, logs, token := fakeProvider(t), captureLogs(t), testToken()

	// A new program can be slow to start for the first time, as on Windows. Only the
	// timeout waits for its whole limit.
	for _, end := range []struct {
		code  secrets.Code
		limit time.Duration
	}{{secrets.Cancelled, time.Minute}, {secrets.Timeout, 10 * time.Second}} {
		code, home := end.code, t.TempDir()
		write(t, home, "sleep", "1")

		ctx, cancel := context.WithTimeout(t.Context(), end.limit)

		if code == secrets.Cancelled {
			go func() {
				for ctx.Err() == nil && read(home, "ran") == "" {
					time.Sleep(time.Millisecond)
				}

				cancel()
			}()
		}

		requireCode(t, check(ctx, provider, home, token), code, token)
		cancel()
		noLeak(t, logs.String(), token)

		if read(home, "ran") == "" || read(home, settings) != "" {
			t.Fatal("claude did not run, or its settings are left")
		}
	}
}

func TestCheckRun(t *testing.T) {
	t.Parallel()

	home, token := t.TempDir(), testToken()
	write(t, home, "out", okLine)
	requireCode(t, check(t.Context(), fakeProvider(t), home, token), "")

	if read(home, "seen-mode") != privateModes(t) ||
		read(home, "seen-settings") != `{"env":{"CLAUDE_CODE_OAUTH_TOKEN":"`+token+`"}}` {
		t.Fatal("bad settings")
	}

	args, env := read(home, "args"), read(home, "env")
	// Nothing changes how Claude talks to its provider either.
	noLeak(t, args+env, token, "CLAUDE_CODE_OAUTH_TOKEN", "TRAFFIC", "RETRIES", "TIMEOUT")

	if args != strings.Join([]string{
		"-p", "Say OK.", "--model", "haiku", "--tools", "", "--strict-mcp-config",
		"--setting-sources", "user", "--no-session-persistence", "--system-prompt",
		"Answer with OK.", "--output-format", "stream-json", "--verbose\n",
	}, "\n") {
		t.Fatalf("bad arguments: %q", args)
	}

	for _, want := range []string{
		"CLAUDE_CONFIG_DIR=" + filepath.Join(home, "config") + "\n",
		"CLAUDE_CODE_TMPDIR=" + filepath.Join(home, "tmp") + "\n",
		"DISABLE_UPDATES=1\n",
	} {
		if !strings.Contains(env, want) {
			t.Fatalf("missing in the environment: %q", want)
		}
	}
}

func TestPrepare(t *testing.T) {
	t.Parallel()

	home, folder := t.TempDir(), t.TempDir()
	vendor := claudecode.Claude("")
	vendor.Folders = []string{folder}
	provider := claudecode.New(vendor)

	tool, err := provider.Prepare(t.Context(), home)
	requireCode(t, err, secrets.ToolMissing)

	if tool != "" || !strings.Contains(err.Error(), folder) {
		t.Fatalf("missing: %q, %v", tool, err)
	}

	script, err := programs.Real(copyClaude(t, t.TempDir()))

	file := programs.New().Executable(standIn)

	err = errors.Join(err, os.Symlink(script, filepath.Join(folder, file)))
	if err != nil {
		t.Fatal(err)
	}

	tool, err = provider.Prepare(t.Context(), home)
	requireCode(t, err, "")

	if tool != script || read(home, "ran") != "" {
		t.Fatalf("got %q, want %q without a request", tool, script)
	}

	write(t, home, "version", "1.0.0 (Claude Code) private")
	tool, err = provider.Prepare(t.Context(), home)
	requireCode(t, err, secrets.ToolUntested, "private")

	if tool != "" {
		t.Fatalf("refused, but got %q", tool)
	}
}

// privateModes are the modes that this system gives a private folder and a private file
// in it. Windows has no such modes.
func privateModes(t *testing.T) string {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "private")
	err := os.Mkdir(folder, 0o700)
	write(t, folder, "file", "")

	private, folderErr := os.Stat(folder)
	file, fileErr := os.Stat(filepath.Join(folder, "file"))

	err = errors.Join(err, folderErr, fileErr)
	if err != nil || private == nil || file == nil {
		t.Fatal(err)

		return ""
	}

	return modes(private, file)
}

// fakeProvider uses the stand-in for Claude that TestMain plays.
func fakeProvider(t *testing.T) *claudecode.Provider {
	t.Helper()

	vendor := claudecode.Claude("")
	vendor.Folders = []string{filepath.Dir(copyClaude(t, t.TempDir()))}

	return claudecode.New(vendor)
}

// copyClaude returns the path of the made-up claude in folder.
func copyClaude(t *testing.T, folder string) string {
	t.Helper()

	path := filepath.Join(folder, programs.New().Executable(standIn))
	testkit.CopyTestProgram(t, path)

	return path
}

func check(ctx context.Context, provider *claudecode.Provider, home, token string) error {
	// Run waits for Check, also when ctx ends.
	free := context.WithoutCancel(ctx)
	_, err := safego.Run(free, func(context.Context) (secrets.Account, error) {
		return provider.Check(ctx, home, secrets.TextData("token", token))
	})

	return err
}

func write(t *testing.T, home, name, content string) {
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
