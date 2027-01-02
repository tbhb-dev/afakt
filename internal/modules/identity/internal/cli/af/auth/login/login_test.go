// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package login_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/login"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	fixtureProof        = "made-up-login-token"
	program             = "af-next"
	yesFlag             = "--yes"
	interactiveRequired = "interactive-required"
	hiddenAgent         = "hidden-agent"
	hiddenCI            = "hidden-ci"
	jsonCase            = "json"
	yesAnswer           = "yes-answer"
	tokenFileFlag       = "--token-file"
	invalidFlag         = "invalid flag"
	noMachineIDCase     = "no-machine-id"
	testServer          = "https://af.example.test:8444"
	testDomain          = "example.test"
	signedInText        = "Signed in"
	agentCase           = "agent"
)

var errMachineID = errors.New(`read C:\Windows\System32 failed`)

type unreadable struct{ t *testing.T }

func (r unreadable) Read([]byte) (int, error) {
	r.t.Fatal("the command read its input")

	return 0, io.EOF
}

type loginCase struct {
	name     string
	args     []string
	want     string
	terminal bool
	inside   bool
	signIn   bool
}

func TestLogin(t *testing.T) {
	t.Parallel()

	paste := joinstring.JoinString{
		Address:     testServer,
		TrustDomain: testDomain,
		TrustBundle: []byte(
			`{"spiffe_sequence":1,"keys":[]}`,
		),
		JoinToken: spiffe.NewSecret(fixtureProof),
	}

	text, err := paste.Encode("afakt_af_")
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "signin.txt")

	err = os.WriteFile(file, []byte("\xef\xbb\xbf"+text+"\r\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	cases := append([]loginCase{
		{"pipe", []string{"-", yesFlag}, signedInText, false, false, true},
		{"file", []string{tokenFileFlag, file, yesFlag}, signedInText, false, false, true},
		{"no-terminal", []string{"-"}, interactiveRequired, false, false, false},
		{agentCase, []string{"-"}, interactiveRequired, true, false, false},
		{hiddenAgent, nil, interactiveRequired, true, false, false},
		{hiddenCI, nil, interactiveRequired, false, false, false},
		{"hidden-no-terminal", nil, interactiveRequired, false, false, false},
		{"no-answer", []string{"-"}, "not-confirmed", true, false, false},
		{"workload", []string{"-", yesFlag}, "in-workload", false, true, false},
		{"argument", []string{text}, "the only argument is -", false, false, false},
		{"flag", []string{"--" + text}, invalidFlag, false, false, false},
		{"worker", []string{"-", yesFlag}, "invalid-sign-in-string", false, false, false},
		{jsonCase, []string{"-", yesFlag, "--json"}, `"schema_version":"v1"`, false, false, true},
	}, extraLoginCases(t, text, file)...)

	for _, trial := range cases {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			checkLogin(t, trial, paste, text, file)
		})
	}
}

func extraLoginCases(t *testing.T, text, file string) []loginCase {
	t.Helper()

	dir, fileFlag := t.TempDir(), tokenFileFlag
	badU, badT, miss := filepath.Join(dir, "u"), filepath.Join(dir, "b"), filepath.Join(dir, "m")

	for path, content := range map[string]string{badU: "\xff\xfeA", badT: "not-valid"} {
		err := os.WriteFile(path, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return []loginCase{
		{"file-no-tty", []string{fileFlag, file}, "--token-file PATH --yes", false, false, false},
		{yesAnswer, []string{"-"}, signedInText, true, false, true},
		{"short-secret", []string{"-" + text}, invalidFlag, false, false, false},
		{"bad-syntax", []string{"--=" + text}, invalidFlag, false, false, false},
		{"mistyped-flag", []string{"--yess"}, "unknown flag: --yess", false, false, false},
		{"mistyped-short", []string{"-y"}, "unknown shorthand flag: 'y'", false, false, false},
		{"missing-arg", []string{fileFlag}, "needs an argument: --token-file", false, false, false},
		{"bad-yes-val", []string{"--yes=" + text}, "invalid value for --yes", false, false, false},
		{"pipe-utf16", []string{"-", yesFlag}, "invalid-utf16", false, false, false},
		{"file-utf16", []string{fileFlag, badU, yesFlag}, fileFlag, false, false, false},
		{"pipe-unreadable", []string{"-", yesFlag}, "stdin-unreadable", false, false, false},
		{"no-f", []string{fileFlag, miss, yesFlag}, "token-file-unreadable", false, false, false},
		{"file-invalid", []string{fileFlag, badT, yesFlag}, fileFlag, false, false, false},
		{noMachineIDCase, []string{"-", yesFlag}, `C:\Windows\System32`, false, false, false},
	}
}

func checkLogin(t *testing.T, trial loginCase, paste joinstring.JoinString, text, file string) {
	t.Helper()

	var out bytes.Buffer

	input := inputFor(t, trial, paste, text)

	root := new(cobra.Command)
	root.Use = program
	root.SilenceUsage, root.SilenceErrors = true, true
	root.SetOut(&out)
	root.SetErr(&out)

	flags := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")
	called := false

	opts := loginOptions(t, trial, input, &out, flags, file, &called)

	root.AddCommand(login.NewCmdLogin(opts, func(
		ctx context.Context, options login.Options, request login.Request,
	) error {
		request.Width = 60

		return login.Run(ctx, options, request)
	}))
	root.SetArgs(append([]string{"login"}, trial.args...))

	err := root.ExecuteContext(t.Context())
	if len(trial.args) == 0 {
		wantCode(t, err, trial.want)

		return
	}

	checkLoginOutput(t, trial, text, &out, called, err)
}

func checkLoginOutput(
	t *testing.T,
	trial loginCase,
	text string,
	out *bytes.Buffer,
	called bool,
	err error,
) {
	t.Helper()

	if err != nil {
		cli.Exit(err, out, cli.OutputMode{Format: cli.ModePlain, Agent: false})
	}

	shown := out.String()
	if strings.Contains(shown, text) || strings.Contains(shown, fixtureProof) {
		t.Fatal("a credential appeared in the output")
	}

	if called != trial.signIn || !strings.Contains(shown, trial.want) {
		t.Errorf("sign-in called = %v, output = %q, want %v and %q",
			called, shown, trial.signIn, trial.want)
	}

	if trial.signIn && err != nil {
		t.Error(errors.Join(err))
	}

	if trial.name == jsonCase {
		checkJSONLogin(t, shown)
	} else if err == nil {
		checkOutputWidth(t, shown)
	}

	t.Log(shown)
}

func checkJSONLogin(t *testing.T, shown string) {
	t.Helper()

	want := []string{
		`"schema_version":"v1"`, `"address":"` + testServer + `"`,
		`"trust_domain":"` + testDomain + `"`, `"new_key":true`,
	}
	for _, field := range want {
		if !strings.Contains(shown, field) {
			t.Errorf("json output missing %s: %q", field, shown)
		}
	}
}

func checkOutputWidth(t *testing.T, shown string) {
	t.Helper()

	const width = 60
	for line := range strings.SplitSeq(shown, "\n") {
		if len(line) > width {
			t.Errorf("login output exceeds %d columns: %q", width, line)
		}
	}
}

func loginOptions(
	t *testing.T, trial loginCase, input io.Reader, out *bytes.Buffer,
	flags *cli.OutputFlags, file string, called *bool,
) login.Options {
	t.Helper()

	return login.Options{
		Process: cli.Process{
			Args: nil, Stdin: input, Stdout: out, Stderr: out, Version: "test",
			LookupEnv: func(key string) (string, bool) {
				if trial.name == hiddenCI && key == "CI" {
					return "true", true
				}

				return "", false
			},
		},
		Output:      flags,
		Program:     program,
		Admin:       "afakt-next",
		DetectAgent: func() bool { return trial.name == agentCase || trial.name == hiddenAgent },
		OutsideWorkload: func() error {
			if trial.inside {
				return identity.ErrInWorkload
			}

			return nil
		},
		Terminal: func() (*os.File, *os.File, error) { return loginTerminal(t, trial, file) },
		Ask: func(_ context.Context, _ cli.OutputMode, prompt, question string) (bool, error) {
			checkAskPrompt(t, prompt, question)

			return trial.name == yesAnswer, nil
		},
		AFID: func() (string, error) {
			if trial.name == noMachineIDCase {
				return "", errMachineID
			}

			return "fake-machine", nil
		},
		Hostname: func() (string, error) { return "test-computer", nil },
		SignIn: func(ctx context.Context, _ bool, exchange login.Exchange) error {
			*called = true
			_, err := exchange(ctx, spiffe.Key{}, true)

			return err
		},
		Exchange: checkExchangeToken(t),
	}
}

func checkExchangeToken(
	t *testing.T,
) func(context.Context, joinstring.JoinString, string, string, spiffe.Key) (identity.LocalSignIn, error) {
	t.Helper()

	return func(
		_ context.Context, join joinstring.JoinString, _, _ string, _ spiffe.Key,
	) (identity.LocalSignIn, error) {
		if join.JoinToken.Reveal() != fixtureProof {
			t.Error("exchange did not receive the token")
		}

		var empty identity.LocalSignIn

		return empty, nil
	}
}

func checkAskPrompt(t *testing.T, prompt, question string) {
	t.Helper()

	if question != "Sign in?" {
		t.Errorf("question = %q, want Sign in?", question)
	}

	for _, want := range []string{
		testServer,
		testDomain,
		"start, read, and stop runs and workloads",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("Ask text missing %q: %q", want, prompt)
		}
	}
}

func loginTerminal(t *testing.T, trial loginCase, file string) (*os.File, *os.File, error) {
	t.Helper()

	if trial.name == agentCase || trial.name == hiddenAgent || trial.name == hiddenCI {
		t.Fatal("login tried to open a terminal")
	}

	if !trial.terminal {
		return nil, nil, os.ErrNotExist
	}

	handle, err := os.Open(filepath.Clean(file))

	return handle, handle, err
}

func inputFor(t *testing.T, trial loginCase, paste joinstring.JoinString, text string) io.Reader {
	t.Helper()

	switch trial.name {
	case "pipe-utf16":
		return strings.NewReader("\xff\xfeA")
	case "pipe-unreadable":
		return iotest.ErrReader(io.ErrUnexpectedEOF)
	case "worker":
		worker, err := paste.Encode("afakt_wt_")
		if err != nil {
			t.Fatal(err)
		}

		return strings.NewReader(worker)
	case noMachineIDCase:
		return strings.NewReader(text)
	}

	if trial.signIn || trial.terminal {
		return strings.NewReader(text)
	}

	return unreadable{t}
}
