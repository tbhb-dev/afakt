// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/errs"
)

var (
	errEscape      = errors.New("\x1b")
	errColor       = errors.New("\x1b[31mred\x1b[0m")
	errBell        = errors.New("\a")
	errDelete      = errors.New("\x7f")
	errCSI         = errors.New("\u009b")
	errTab         = errors.New("a\tb")
	errInvalidUTF8 = errors.New("a\xffb")
	errPlain       = errors.New("café closed")
)

var errMulti = errors.New("bad\r\ninput\nagain")

var errFlag = errors.New("bad flag")

func TestUpdateAvailableError(t *testing.T) {
	t.Parallel()

	err := new(cli.UpdateAvailableError)
	if got := err.Error(); got != "update available" {
		t.Errorf("UpdateAvailableError.Error() = %q", got)
	}
}

func TestStartDir(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]string{"": ".", "/checkout/docs": "/checkout/docs"} {
		got := cli.StartDir(func(name string) string {
			return map[string]string{"BUILD_WORKING_DIRECTORY": value}[name]
		})
		if got != want {
			t.Errorf("StartDir() with %q = %q, want %q", value, got, want)
		}
	}
}

func TestExit(t *testing.T) {
	t.Parallel()

	root := new(cobra.Command)
	root.Use = "af"

	mode := cli.OutputMode{Format: cli.ModePlain, Agent: false}

	for _, testCase := range []struct {
		err      error
		exitCode int
		line     string
		hint     string
	}{
		{nil, 0, "", ""},
		{errMulti, 1, "error: failure: bad input again\n", ""},
		{errEscape, 1, "error: failure: \\x1b\n", ""},
		{errColor, 1, "error: failure: \\x1b[31mred\\x1b[0m\n", ""},
		{errBell, 1, "error: failure: \\x07\n", ""},
		{errDelete, 1, "error: failure: \\x7f\n", ""},
		{errCSI, 1, "error: failure: \\u009b\n", ""},
		{errTab, 1, "error: failure: a\\x09b\n", ""},
		{errInvalidUTF8, 1, "error: failure: a\ufffdb\n", ""},
		{errPlain, 1, "error: failure: café closed\n", ""},
		{cli.FlagErrorFunc(root, errFlag), 1, "error: usage: bad flag\n", "af --help"},
		{&cli.CancelError{}, 2, "error: interrupted: interrupted\n", ""},
		{context.Canceled, 2, "error: interrupted: context canceled\n", ""},
		{errs.ErrWriteRefused, 3, "error: write-refused: content write refused\n", ""},
		{
			fmt.Errorf("read: %w", errs.ErrMissingCredentials),
			4,
			"error: missing-credentials: read: missing credentials\n",
			"",
		},
		{errs.ErrTargetChanged, 75, "error: target-changed: target changed\n", ""},
		{&cli.NoResultsError{}, 1, "error: no-results: no results\n", ""},
		{&cli.UpdateAvailableError{}, 100, "", ""},
		{&cli.ModeError{Err: &cli.UpdateAvailableError{}, Mode: mode}, 100, "", ""},
		{&cli.ExitError{ExitCode: -1}, 1, "error: child-exit: child exited with status -1\n", ""},
		{&cli.ExitError{ExitCode: 0}, 0, "", ""},
		{&cli.ExitError{ExitCode: 42}, 42, "error: child-exit: child exited with status 42\n", ""},
		{&cli.SilentError{Err: errs.ErrTargetChanged}, 75, "", ""},
		{fmt.Errorf("read: %w", repairError{}), 1, "error: failure: read: broken\n", "afakt repair"},
	} {
		var stderr strings.Builder

		got := cli.Exit(testCase.err, &stderr, mode)
		if got != testCase.exitCode || stderr.String() != testCase.line {
			t.Errorf("Exit(%+v) returned %d, %q", testCase, got, stderr.String())
		}

		checkJSONExit(t, testCase.err, testCase.exitCode, testCase.line != "", testCase.hint)
	}
}

func checkJSONExit(t *testing.T, err error, want int, reported bool, hint string) {
	t.Helper()

	var stderr strings.Builder

	status := cli.Exit(err, &stderr, cli.OutputMode{Format: cli.ModeJSON, Agent: false})
	if status != want {
		t.Errorf("JSON Exit(%v) = %d, want %d", err, status, want)
	}

	if !reported {
		if stderr.Len() != 0 {
			t.Errorf("unexpected diagnostic %q", stderr.String())
		}

		return
	}

	//nolint:tagliatelle // The CLI error schema requires exit_code.
	var diagnostic struct {
		ExitCode int     `json:"exit_code"`
		Hint     *string `json:"hint"`
	}

	decodeErr := json.Unmarshal([]byte(stderr.String()), &diagnostic)
	if decodeErr != nil {
		t.Fatal(decodeErr)
	}

	if diagnostic.ExitCode != status || diagnostic.Hint == nil || *diagnostic.Hint != hint {
		t.Errorf("JSON Exit(%v) returned %d, %q", err, status, stderr.String())
	}
}

const agentKey = "AI_AGENT"

const (
	prefix    = "AFAKT_NEXT_"
	outputKey = prefix + "OUTPUT"
	badFormat = "bad"
)

const codexKey = "CODEX_THREAD_ID"

func TestOutputFlags(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		flags string
		env   map[string]string
		tty   bool
		want  string
	}{
		{"", nil, true, cli.ModeHuman},
		{"", nil, false, cli.ModePlain},
		{"", map[string]string{agentKey: ""}, true, cli.ModeHuman},
		{"", map[string]string{outputKey: "json"}, true, cli.ModeJSON},
		{"", map[string]string{outputKey: "human", agentKey: "1"}, false, cli.ModeHuman},
		{"", map[string]string{agentKey: "1"}, true, cli.ModeJSON},
		{"", map[string]string{"CLAUDECODE": "1"}, false, cli.ModeJSON},
		{"", map[string]string{codexKey: "test"}, false, cli.ModeJSON},
		{"", map[string]string{codexKey: ""}, false, cli.ModePlain},
		{"", map[string]string{outputKey: cli.ModePlain, agentKey: "1"}, true, cli.ModePlain},
		{"--json", map[string]string{outputKey: cli.ModeHuman}, true, cli.ModeJSON},
		{"--plain", nil, true, cli.ModePlain},
		{"--format=human", nil, false, cli.ModeHuman},
		{"--format=json", nil, true, cli.ModeJSON},
		{"--format=plain", nil, true, cli.ModePlain},
		{"--format=", nil, true, ""},
		{"--format=bad", nil, true, ""},
		{"--plain --format=json", nil, true, ""},
		{"--plain --format=plain", nil, true, cli.ModePlain},
		{"--json --format=json", nil, true, cli.ModeJSON},
		{"--plain --json", nil, true, ""},
		{"--json --format=plain", nil, true, ""},
		{"", map[string]string{outputKey: badFormat}, true, ""},
	} {
		root := new(cobra.Command)
		opts := cli.RegisterOutputFlags(root, prefix)

		err := root.ParseFlags(strings.Fields(testCase.flags))
		if err != nil {
			t.Fatal(err)
		}

		getenv := func(key string) string { return testCase.env[key] }
		got, err := opts.Mode(getenv, testCase.tty)

		_, usage := errors.AsType[*cli.FlagError](err)
		if got.Format != testCase.want || (testCase.want == "" && !usage) ||
			(testCase.want != "" && err != nil) {
			t.Errorf("Mode(%+v) = %+v, %v", testCase, got, err)
		}
	}
}

func TestSubcommandOutput(t *testing.T) {
	t.Parallel()

	root := new(cobra.Command)
	opts := cli.RegisterOutputFlags(root, prefix)
	child := new(cobra.Command)
	child.Use = "read"
	root.AddCommand(child)

	err := child.ParseFlags([]string{"--format=human"})
	if err != nil {
		t.Fatal(err)
	}

	env := map[string]string{agentKey: "1"}
	got, err := opts.Mode(func(key string) string { return env[key] }, false)

	if err != nil || !got.Agent || got.Format != cli.ModeHuman {
		t.Fatalf("Mode returned %+v, %v", got, err)
	}
}

func TestInvalidOutputEnvironment(t *testing.T) {
	t.Parallel()

	opts := cli.RegisterOutputFlags(new(cobra.Command), prefix)

	env := map[string]string{outputKey: badFormat}
	_, err := opts.Mode(func(key string) string { return env[key] }, false)

	if err == nil || !strings.Contains(err.Error(), outputKey) {
		t.Fatalf("expected %s in error, got %v", outputKey, err)
	}
}

// The variables of another program, such as the present afakt, change nothing.
func TestOutputPrefix(t *testing.T) {
	t.Parallel()

	opts := cli.RegisterOutputFlags(new(cobra.Command), prefix)
	env := map[string]string{"AFAKT_OUTPUT": badFormat}

	got, err := opts.Mode(func(key string) string { return env[key] }, false)
	if err != nil || got.Format != cli.ModePlain {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestFlagErrorFunc(t *testing.T) {
	t.Parallel()

	root := new(cobra.Command)
	root.Use = "test"
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.SetArgs([]string{"--unknown"})

	err := root.Execute()
	if _, ok := errors.AsType[*cli.FlagError](err); !ok {
		t.Fatalf("expected FlagError, got %T: %v", err, err)
	}
}

// pflag repeats a wrong value in its error, and strconv repeats it in the cause. A value
// can be a pasted token, so neither gets into ours.
func TestFlagErrorHasNoValue(t *testing.T) {
	t.Parallel()

	const value = "a-pasted-token"

	for _, test := range []struct{ arg, want string }{
		{"--count=" + value, "invalid value for --count, which takes the type int"},
		{"-c" + value, "invalid value for --count, which takes the type int"},
		{"--all=" + value, "invalid value for --all, which takes the type bool"},
		{"--address=" + value, "invalid value for --address, which takes an IP address"},
		{"--name=" + value, "a name is short"},
	} {
		var address netip.Addr

		root := new(cobra.Command)
		root.Run = func(*cobra.Command, []string) {}
		root.SilenceErrors, root.SilenceUsage = true, true
		root.SetFlagErrorFunc(cli.FlagErrorFunc)
		root.Flags().IntP("count", "c", 0, "")
		root.Flags().Bool("all", false, "")
		root.Flags().TextVar(&address, "address", netip.Addr{}, "an IP address")
		root.Flags().Func("name", "", func(string) error {
			return cli.NewCodeError("usage", "a name is short")
		})
		root.SetArgs([]string{test.arg})

		err := root.Execute()
		if err == nil || err.Error() != test.want {
			t.Errorf("%s: %v", test.arg, err)
		}

		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			if strings.Contains(fmt.Sprintf("%v %#v", cause, cause), value) {
				t.Errorf("%s: the value is in %T", test.arg, cause)
			}
		}
	}
}

func TestExitJSON(t *testing.T) {
	t.Parallel()

	var stderr strings.Builder

	mode := cli.OutputMode{Format: cli.ModeJSON, Agent: false}
	status := cli.Exit(errs.ErrTargetChanged, &stderr, mode)

	const want = `{"code":"target-changed","exit_code":75,"hint":"",` +
		`"message":"target changed","schema_version":"v1"}` + "\n"

	if status != 75 || stderr.String() != want {
		t.Fatalf("Exit returned %d, %q", status, stderr.String())
	}
}

func TestChildExit(t *testing.T) {
	t.Parallel()

	const status = 137

	var plain cli.OutputMode

	asJSON := cli.OutputMode{Format: cli.ModeJSON, Agent: false}
	for _, mode := range []cli.OutputMode{plain, asJSON} {
		checkDiagnostic(t, cli.ChildExit(status, nil), mode, status, "")
	}

	for _, test := range []struct {
		err     error
		code    string
		message string
	}{
		{err: errPlain, code: "child-exit", message: "child exited with status 137: " + errPlain.Error()},
		{err: cli.NewCodeError("example", "reason"), code: "example", message: "reason"},
	} {
		err := cli.ChildExit(status, test.err)
		checkDiagnostic(t, err, plain, status, "error: "+test.code+": "+test.message+"\n")
		checkDiagnostic(t, err, asJSON, status, fmt.Sprintf(
			`{"code":%q,"exit_code":137,"hint":"","message":%q,"schema_version":"v1"}`+"\n",
			test.code, test.message,
		))
	}
}

func TestCodeError(t *testing.T) {
	t.Parallel()

	const (
		code    = "server-unreachable"
		message = "No server answers @ ? #"
	)

	coded := cli.NewCodeError(code, message)
	wrapped := fmt.Errorf("postgres://u:%s@db: %w", t.Name(), coded)
	plain := cli.OutputMode{Format: cli.ModePlain, Agent: false}
	asJSON := cli.OutputMode{Format: cli.ModeJSON, Agent: false}

	check := func(err error, status int, code, message string) {
		t.Helper()

		checkDiagnostic(t, err, plain, status, "error: "+code+": "+message+"\n")
		checkDiagnostic(t, err, asJSON, status, fmt.Sprintf(
			`{"code":%q,"exit_code":%d,"hint":"","message":%q,"schema_version":"v1"}`+"\n",
			code, status, message,
		))
	}

	for _, err := range []error{
		coded,
		wrapped,
		errors.Join(errs.ErrTargetChanged, wrapped),
		&cli.ModeError{Err: wrapped, Mode: cli.OutputMode{Format: "", Agent: false}},
	} {
		if got, ok := cli.ErrorCode(err); !ok || got != code {
			t.Errorf("ErrorCode(%v) = %q, %t", err, got, ok)
		}
	}

	check(coded, 1, code, message)
	check(wrapped, 1, code, message)
	check(errors.Join(errs.ErrTargetChanged, wrapped), 1, code, message)
	check(&cli.ToolError{Err: wrapped}, 125, code, message)
	check(errors.Join(wrapped, context.Canceled), 2, "interrupted", "interrupted")
	check(errors.Join(wrapped, &cli.CancelError{}), 2, "interrupted", "interrupted")
	check(cli.NewCodeError("http-401", message), 1, "http-401", message)

	for _, invalid := range []string{"", "Server", "a b", "a_b", "-a", "a-", "a--b", "1a", "a\nb"} {
		check(cli.NewCodeError(invalid, message), 1, "failure", message)
	}

	// A ModeError chooses the format, whatever the caller asks for.
	text := "error: " + code + ": " + message + "\n"
	checkDiagnostic(t, &cli.ModeError{Err: wrapped, Mode: plain}, asJSON, 1, text)

	object := fmt.Sprintf(
		`{"code":%q,"exit_code":1,"hint":"","message":%q,"schema_version":"v1"}`,
		code,
		message,
	)
	checkDiagnostic(t, &cli.ModeError{Err: coded, Mode: asJSON}, plain, 1, object+"\n")

	for _, err := range []error{nil, errPlain} {
		if got, ok := cli.ErrorCode(err); ok || got != "" {
			t.Errorf("ErrorCode(%v) = %q, %t", err, got, ok)
		}
	}
}

func checkDiagnostic(t *testing.T, err error, mode cli.OutputMode, status int, want string) {
	t.Helper()

	var stderr strings.Builder

	got := cli.Exit(err, &stderr, mode)
	if got != status || stderr.String() != want {
		t.Errorf("Exit(%q) returned %d, %q, want %d, %q", err, got, &stderr, status, want)
	}
}

type repairError struct{}

func (repairError) Error() string { return "broken" }
func (repairError) Hint() string  { return "afakt repair" }

func TestWrapArgs(t *testing.T) {
	t.Parallel()

	cmd := new(cobra.Command)
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	err := cmd.ValidateArgs([]string{"file"})
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.ValidateArgs(nil)
	if _, ok := errors.AsType[*cli.FlagError](err); !ok {
		t.Fatalf("expected FlagError, got %T: %v", err, err)
	}
}

// Each item takes 10 bytes, and the line about missing items takes 5.
func encodeItems(total int) func(int) ([]byte, error) {
	return func(shown int) ([]byte, error) {
		text := strings.Repeat("123456789\n", shown)
		if shown < total {
			text += "more\n"
		}

		return []byte(text), nil
	}
}

func TestWriteBounded(t *testing.T) {
	t.Parallel()

	for _, item := range []struct {
		name                string
		total, limit, shown int
	}{
		{"nothing", 0, 100, 0},
		{"everything fits", 5, 100, 5},
		{"exactly the limit", 10, 100, 10},
		{"one byte over", 10, 99, 9},
		{"exactly the limit without the last items", 10, 65, 6},
		{"one byte less", 10, 64, 5},
		{"only the first item fits", 10, 15, 1},
		{"first item is too long", 10, 14, 0},
		{"only item is too long", 1, 9, 0},
		{"not even zero items fit", 10, 1, 0},
		{"no limit", 1000, 0, 1000},
	} {
		t.Run(item.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			encode := encodeItems(item.total)

			err := cli.WriteBounded(&out, item.total, item.limit, encode)
			if err != nil {
				t.Fatal(err)
			}

			want, _ := encode(item.shown)
			if out.String() != string(want) {
				t.Errorf("got %q, want %q", &out, want)
			}
		})
	}
}

// Whichever call of encode fails, its error comes back and nothing is written.
func TestWriteBoundedEncodeError(t *testing.T) {
	t.Parallel()

	const total, limit = 10, 65

	encode := encodeItems(total)

	for failing := 1; ; failing++ {
		var out strings.Builder

		calls := 0

		err := cli.WriteBounded(&out, total, limit, func(shown int) ([]byte, error) {
			calls++
			if calls == failing {
				return nil, errPlain
			}

			return encode(shown)
		})

		if calls < failing {
			if failing < 4 {
				t.Errorf("encode ran only %d times", calls)
			}

			return
		}

		if !errors.Is(err, errPlain) || calls != failing || out.Len() != 0 {
			t.Errorf("call %d failed: got %v after %d calls, wrote %q", failing, err, calls, &out)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errPlain }

func TestWriteBoundedWriteError(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, 65} {
		err := cli.WriteBounded(failingWriter{}, 10, limit, encodeItems(10))
		if !errors.Is(err, errPlain) {
			t.Errorf("limit %d: got %v", limit, err)
		}
	}
}

// Each unit starts where the one below it is full.
func TestAge(t *testing.T) {
	t.Parallel()

	const day = 24 * time.Hour

	for _, item := range []struct {
		since time.Duration
		want  string
	}{
		{-time.Second, "0s"},
		{59 * time.Second, "59s"},
		{time.Minute, "1m"},
		{time.Hour - time.Second, "59m"},
		{time.Hour, "1h"},
		{day - time.Second, "23h"},
		{day, "1d"},
	} {
		if got := cli.Age(item.since); got != item.want {
			t.Errorf("Age(%s) = %q, want %q", item.since, got, item.want)
		}
	}
}
