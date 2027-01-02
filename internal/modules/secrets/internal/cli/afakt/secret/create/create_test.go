// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/cli/afakt/secret/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	// marker is the value in these tests. No output and no error may have it.
	marker = "made-up-value-for-this-test"

	github, claude = "github-token", "claude-code-oauth-token"
	unreadAnswer   = "error: server-answer: "
	printed        = "work\n" // What the command writes for a new secret.
	invoked        = "afakt-next --socket /run/server.sock"
	afInvoked      = "af-next --socket /run/server.sock"
)

var _ error = (*json.SyntaxError)(nil) // Tells errortype how encoding/json uses it.

func options(env ...string) (create.Options, *cobra.Command) {
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true

	var process cli.Process

	process.LookupEnv = func(key string) (string, bool) {
		if !slices.Contains(env, key) {
			return "", false
		}

		return "1", true
	}

	return create.Options{
		Invocation:         func() string { return invoked },
		WorkloadInvocation: func() string { return afInvoked },
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: "http://never.invalid", Socket: "", CheckPeer: nil, Timeout: 0,
				MaxAnswer: 0,
			})
		},
		Process:  process,
		Output:   cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
		Prompter: new(person),
	}, root
}

// execute runs the command line with run in place of the command's own runner.
func execute(
	t *testing.T, opts create.Options, root *cobra.Command, run create.Runner,
	stdin io.Reader, args ...string,
) (int, string) {
	t.Helper()

	var out strings.Builder

	root.AddCommand(create.NewCmdCreate(opts, run))
	root.SetArgs(append([]string{"create"}, args...))
	root.SetIn(stdin)
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestParsing(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ args, want string }{
		{"github-token work", github + " work token plain"},
		{"claude-code-oauth-token primary", "claude-code-oauth-token primary token plain"},
		{"ssh-key deploy --json", "ssh-key deploy privateKey json"},
		{"codex-login chat --plain", "codex-login chat auth plain"},
	} {
		var got string

		opts, root := options()
		status, out := execute(t, opts, root,
			func(_ context.Context, _ create.Server, request create.Request) error {
				got = strings.Join([]string{
					request.Type, request.Name, request.Field, request.Format,
				}, " ")

				if request.Prompter != nil {
					got += " asks"
				}

				return nil
			}, strings.NewReader(""), strings.Fields(test.args)...)

		if status != 0 || got != test.want {
			t.Errorf("%s: exit %d, %q, output %q", test.args, status, got, out)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()

	const counted = "give TYPE and NAME"

	const types = "It takes: agy-login, anthropic-api-key, claude-code-oauth-token, codex-login, " +
		"gemini-api-key, github-packages-token, github-token, openai-api-key, ssh-key"

	for _, test := range []struct{ args, want string }{
		{"", counted},
		{github, counted},
		{"github-token work " + marker, counted},
		{"github-app work", types}, // It has two fields.
		{"nothing work", types},
		{marker + " work", types},
		{"github-token work --value=" + marker, "unknown flag: --value"},
		{"github-token work --format yaml", "output format must be"},
	} {
		opts, root := options()
		root.SetFlagErrorFunc(cli.FlagErrorFunc)

		status, out := execute(t, opts, root,
			func(context.Context, create.Server, create.Request) error {
				t.Errorf("%s: the runner ran", test.args)

				return nil
			}, strings.NewReader(""), strings.Fields(test.args)...)

		if status != 1 || !strings.HasPrefix(out, "error: usage: ") ||
			!strings.Contains(out, test.want) || strings.Contains(out, marker) {
			t.Errorf("%s: exit %d, output %q", test.args, status, out)
		}
	}
}

func TestRunnerErrors(t *testing.T) {
	t.Parallel()

	failed := cli.NewCodeError("secret-exists", "another secret has this name")

	for _, args := range []string{"github-token work", "github-token work --json"} {
		opts, root := options()
		status, out := execute(t, opts, root,
			func(context.Context, create.Server, create.Request) error { return failed },
			strings.NewReader(""), strings.Fields(args)...)

		if status != 1 || !strings.Contains(out, "secret-exists") {
			t.Errorf("%s: exit %d, output %q", args, status, out)
		}
	}

	opts, root := options()
	opts.Client = func() (*sdk.Client, error) {
		return nil, cli.NewCodeError("socket-required", "x")
	}

	status, out := execute(t, opts, root, create.Run, strings.NewReader(marker),
		github, "work")
	if status != 1 || out != "error: socket-required: x\n" {
		t.Errorf("without a socket: exit %d, output %q", status, out)
	}
}

// A person is asked only at a terminal, and only in human output.
func TestPromptOrPipe(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args string
		env  []string
		asks bool
	}{
		{"", nil, true},
		{"--format=human", nil, true},
		{"--json", nil, false},
		{"--plain", nil, false},
		{"", []string{"CI"}, false},
		{"", []string{"CLAUDECODE"}, false},
	} {
		terminal, user, err := pty.Open()
		if err != nil {
			t.Fatal(err)
		}

		var asks bool

		var out strings.Builder

		opts, root := options(test.env...)
		root.AddCommand(create.NewCmdCreate(opts,
			func(_ context.Context, _ create.Server, request create.Request) error {
				asks = request.Prompter != nil

				return nil
			}))
		root.SetArgs(append([]string{"create", github, "work"}, strings.Fields(test.args)...))
		root.SetIn(user)
		root.SetOut(&out)
		root.SetErr(user)

		err = errors.Join(root.ExecuteContext(t.Context()), user.Close(), terminal.Close())
		if err != nil || asks != test.asks {
			t.Errorf("%s %v: asks %t, %v", test.args, test.env, asks, err)
		}
	}
}

// errEmpty makes the fake answer a dry run with a success that has nothing in it.
var errEmpty = errors.New("an empty answer")

// fake is a server that stores what it gets.
type fake struct {
	got      []string
	limited  bool // Whether the request had a deadline.
	err      error
	noAnswer bool
	asked    []string // The dry runs, each with whatever data it had.
	refusal  error    // What a dry run gets.
}

func (f *fake) CreateSecretWithResponse(
	ctx context.Context, params *secrets.CreateSecretParams, body secrets.NewSecret,
	_ ...secrets.RequestEditorFn,
) (*secrets.CreateSecretResponse, error) {
	if params != nil && params.DryRun != nil && *params.DryRun {
		sent := body.Type + " " + body.Name
		if body.Data != nil {
			sent += " " + string(*body.Data)
		}

		f.asked = append(f.asked, sent)

		response := new(secrets.CreateSecretResponse)
		if f.refusal == nil {
			response.JSON200 = new(secrets.NewSecretDryRun)
		}

		if errors.Is(f.refusal, errEmpty) {
			return response, nil
		}

		return response, f.refusal
	}

	_, f.limited = ctx.Deadline()

	data := []byte(nil)
	if body.Data != nil {
		data = *body.Data
	}

	f.got = append(f.got, body.Type+" "+body.Name+" "+string(data))

	response := new(secrets.CreateSecretResponse)

	if !f.noAnswer {
		created := new(secrets.Secret)
		created.Name, created.Type, created.Id = body.Name, body.Type, "secret_1"
		response.JSON201 = created
	}

	return response, f.err
}

// person types or pastes at the hidden prompt.
type person struct {
	typed, question string
	err             error
}

func (p *person) Secret(_ context.Context, question string) (cliprompt.SecretValue, error) {
	p.question = question

	return cliprompt.SecretValue(p.typed), p.err
}

func request(kind string, stdin io.Reader, out io.Writer) create.Request {
	field := "token"
	if kind == sshKey {
		field = "privateKey"
	}

	return create.Request{
		Type: kind, Name: named, Field: field, Format: cli.ModePlain,
		Stdin: stdin, Out: out, ErrOut: out, Prompter: nil,
		Invocation: invoked, WorkloadInvocation: afInvoked,
	}
}

func TestStandardInput(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 32<<10)

	for _, test := range []struct{ kind, input, sent string }{
		{github, marker, `{"token":"` + marker + `"}`},
		{github, marker + "\n", `{"token":"` + marker + `"}`},
		{github, marker + "\r\n", `{"token":"` + marker + `"}`},
		{github, " a b \n", `{"token":" a b "}`},
		{github, long + "\r\n", `{"token":"` + long + `"}`},
		// claude can show a token on two lines.
		{claude, " sk-ant-made-\r\n up \n", `{"token":"sk-ant-made-up"}`},
		// A file of several lines stays whole.
		{sshKey, "BEGIN\nKEY\nEND\n", `{"privateKey":"BEGIN\nKEY\nEND\n"}`},
	} {
		var out strings.Builder

		server := new(fake)
		err := create.Run(
			t.Context(), server, request(test.kind, strings.NewReader(test.input), &out),
		)

		if err != nil || out.String() != printed || !server.limited ||
			!slices.Equal(server.got, []string{test.kind + " work " + test.sent}) {
			t.Errorf("%.40q: %v, out %q, sent %.80q", test.input, err, &out, server.got)
		}
	}
}

func TestRefusedValues(t *testing.T) {
	t.Parallel()

	const missing = "value-missing"

	for _, test := range []struct {
		kind  string
		input io.Reader
		code  string
	}{
		{github, strings.NewReader(""), missing},
		{github, strings.NewReader("\n"), missing},
		{claude, strings.NewReader("  \n \n"), missing},
		{github, strings.NewReader(marker + strings.Repeat("a", 32<<10)), "secret-too-large"},
		{github, strings.NewReader(marker + "\xff"), "value-invalid"},
		{github, broken{}, ""},
	} {
		var out strings.Builder

		server := new(fake)
		err := create.Run(t.Context(), server, request(test.kind, test.input, &out))

		code, _ := cli.ErrorCode(err)
		if err == nil || code != test.code || len(server.got) != 0 ||
			strings.Contains(fmt.Sprint(err, &out), marker) {
			t.Errorf("%s: %v, sent %d", test.code, err, len(server.got))
		}
	}
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// A server that can't save the secret gets no value, and nobody is asked for one.
func TestAsksBeforeTheValue(t *testing.T) {
	t.Parallel()

	refused := new(sdk.Error)
	refused.Status, refused.Problem.Code = 503, "SecretStoreLocked"
	refused.Problem.Detail = "the keychain is locked"

	for _, test := range []struct {
		refusal error
		status  int
		output  string
	}{
		{refused, 1, "error: secret-store-locked: the keychain is locked\n"},
		{sdk.ErrUnknownResult, 1, "error: server-unreachable: The server didn't get the value"},
		{new(json.SyntaxError), 1, unreadAnswer},
		{errEmpty, 1, unreadAnswer},
		{context.Canceled, 2, "error: interrupted: "},
	} {
		for _, typed := range []bool{false, true} {
			var out strings.Builder

			input := strings.NewReader(marker)
			user := &person{typed: marker, question: "", err: nil}
			asked := request(github, input, &out)

			if typed {
				asked.Prompter = user
			}

			server := new(fake)
			server.refusal = test.refusal
			status := cli.Exit(create.Run(t.Context(), server, asked), &out,
				cli.OutputMode{Format: "", Agent: false})

			if status != test.status || !strings.HasPrefix(out.String(), test.output) ||
				input.Len() != len(marker) || user.question != "" || len(server.got) != 0 ||
				!slices.Equal(server.asked, []string{github + " work"}) {
				t.Errorf("%v: exit %d, out %q, asked %q, sent %d, read %d", test.refusal,
					status, &out, server.asked, len(server.got), len(marker)-input.Len())
			}
		}
	}
}

// A terminal would show what someone types, so it isn't read without a prompt.
func TestTerminalWithoutPrompt(t *testing.T) {
	t.Parallel()

	terminal, user, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = errors.Join(user.Close(), terminal.Close()) })

	server := new(fake)
	err = create.Run(t.Context(), server, request(github, user, io.Discard))

	code, _ := cli.ErrorCode(err)
	if code != "interactive-required" || len(server.got) != 0 {
		t.Errorf("got %v", err)
	}
}

// An interrupt ends the wait for input, and nothing is stored, also when the input ends
// at the same time.
func TestInterruptedInput(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	input, writer := io.Pipe()

	t.Cleanup(func() { _ = writer.Close() })

	server := new(fake)
	done := make(chan error, 1)

	go func() { done <- create.Run(ctx, server, request(github, input, io.Discard)) }()

	_, err := io.WriteString(writer, "part")
	if err != nil {
		t.Fatal(err)
	}

	cancel()

	err = <-done
	if !errors.Is(err, context.Canceled) || len(server.got) != 0 {
		t.Errorf("got %v, sent %q", err, server.got)
	}
}

func TestPrompt(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		kind, typed string
		err         error
		sent        string
		status      int
		output      string
	}{
		{github, "  " + marker + " ", nil, `{"token":"` + marker + `"}`, 0, printed},
		{claude, "sk-made  up", nil, `{"token":"sk-madeup"}`, 0, printed},
		{github, "", cliprompt.ErrCanceled, "", 2, "error: interrupted: interrupted\n"},
		{github, "", cliprompt.ErrTooLong, "", 1, "error: secret-too-large: "},
		{github, "", context.Canceled, "", 2, "error: interrupted: context canceled\n"},
	} {
		var out strings.Builder

		server := new(fake)
		asked := request(test.kind, strings.NewReader("not this"), &out)
		asked.Prompter = &person{typed: test.typed, question: "", err: test.err}

		status := cli.Exit(create.Run(t.Context(), server, asked), &out,
			cli.OutputMode{Format: "", Agent: false})

		sent := []string(nil)
		if test.sent != "" {
			sent = []string{test.kind + " work " + test.sent}
		}

		if status != test.status || !strings.Contains(out.String(), test.output) ||
			!slices.Equal(server.got, sent) || strings.Contains(out.String(), marker) {
			t.Errorf(
				"%s %q: exit %d, out %q, sent %q", test.kind, test.typed, status, &out, server.got,
			)
		}
	}
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	refused := new(sdk.Error)
	refused.Status, refused.Problem.Code = 409, "SecretExists"
	refused.Problem.Detail = "another secret has this name"

	for _, test := range []struct {
		server *fake
		format string
		status int
		output string
	}{
		{
			new(fake), cli.ModeJSON, 0,
			`{"schema_version":"v1","secret":{"createdAt":"","expiry":"",` +
				`"id":"secret_1","name":"work","revision":0,"state":"","type":"github-token","version":0}}`,
		},
		{
			&fake{got: nil, limited: false, err: refused, noAnswer: true, asked: nil, refusal: nil},
			cli.ModePlain, 1, "error: secret-exists: another secret has this name\n",
		},
		{
			&fake{got: nil, limited: false, err: nil, noAnswer: true, asked: nil, refusal: nil},
			cli.ModePlain, 1, unreadAnswer,
		},
	} {
		var out strings.Builder

		asked := request(github, strings.NewReader(marker), &out)
		asked.Format = test.format

		status := cli.Exit(create.Run(t.Context(), test.server, asked), &out,
			cli.OutputMode{Format: "", Agent: false})

		got := out.String()
		if test.format == cli.ModeJSON {
			got = sorted(t, got)
		}

		if status != test.status || !strings.HasPrefix(got, test.output) ||
			strings.Contains(got, marker) {
			t.Errorf("exit %d, out %q", status, got)
		}
	}
}

// sorted writes a JSON text again with its keys in order.
func sorted(t *testing.T, text string) string {
	t.Helper()

	var value any

	err := json.Unmarshal([]byte(text), &value)
	if err != nil {
		t.Fatal(err)
	}

	again, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(again)
}
