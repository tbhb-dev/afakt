// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/llm/profile/create"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	noSecret = "claude-code primary"
	work     = noSecret + " --secret work"
	saved    = noSecret + " secret_4" // What the server gets from work.
	ready    = `{"state":"ready"}`
	done     = "Profile claude-code:primary is ready.\n"
	exists   = "The LLM profile claude-code:primary exists now, but "
	unsure   = "LLM profile claude-code:primary exists now, but the server didn't say whether it's ready"
	hint     = "The server is still loading the secret. If macOS asks for permission, " +
		"choose Always Allow.\n"
	//nolint:gosec // The word "token" is in a type's name.
	secrets = `[{"id":"secret_1","name":"chat","type":"codex-login","state":"ready"},
		{"id":"secret_2","name":"old","type":"claude-code-oauth-token","state":"needs-rotation"},
		{"id":"secret_3","name":"new","type":"claude-code-oauth-token","state":"unchecked"},
		{"id":"secret_4","name":"work","type":"claude-code-oauth-token","state":"ready"}]`

	pasted   = " sk-ant-oat01-made-\r\n up " // claude can show a token on two lines.
	recovery = "try: afakt llm profile create claude-code primary --secret claude-code-primary ("
)

type profile = factory.LLMProfile

// fake is a server that answers with JSON. Any method that isn't here panics, so a test
// fails if the command asks for a new sign-in.
type fake struct {
	factory.Server //exhaustruct:optional

	profiles, view, failing string        //exhaustruct:optional // failing is what gives err.
	delay                   time.Duration //exhaustruct:optional // Of the view.
	err                     error         //exhaustruct:optional
	created                 string        //exhaustruct:optional // The requests for a profile.
}

//nolint:ireturn // It returns records.
func answer[T any](server *fake, method, text string) (T, error) {
	var value T
	if server.failing == method {
		return value, errors.Join(server.err)
	}

	return value, errors.Join(json.Unmarshal([]byte(text), &value))
}

func (f *fake) LLMProfiles(context.Context) ([]profile, error) {
	return answer[[]profile](f, "profiles", "["+f.profiles+"]")
}

func (f *fake) Secrets(context.Context) ([]factory.Secret, error) {
	return answer[[]factory.Secret](f, "secrets", secrets)
}

func (f *fake) CreateLLMProfile(_ context.Context, kind, name, secretID string) (profile, error) {
	f.created += kind + " " + name + " " + secretID

	return answer[profile](f, "create", `{"id":"llm_profile_1"}`)
}

func (f *fake) ViewLLMProfile(_ context.Context, ref string) (profile, error) {
	<-time.After(f.delay)

	return answer[profile](f, "view of "+ref, f.view)
}

// check runs the command. It wants standard output and then standard error to be want if
// status is 0, and otherwise to start with it. created is what the server gets.
func check(t *testing.T, server *fake, args string, status int, want string, created ...string) {
	t.Helper()

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.Server = server
	cmd := create.NewCmdCreate(deps, create.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(strings.Fields(args))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	//nolint:exhaustruct_v5 // Plain text is the default.
	got := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, cmdutil.OutputMode{})

	output := stdout.String() + stderr.String()
	if got != status || !strings.HasPrefix(output, want) || (got == 0 && output != want) ||
		server.created != strings.Join(created, "") {
		t.Errorf("%s: %d, %q, want %q, created %q", args, got, output, want, server.created)
	}
}

// Nothing here asks for a sign-in, also for the second profile with a secret.
func TestCreate(t *testing.T) {
	t.Parallel()

	others := `{"provider":"claude-code","name":"other"},{"provider":"codex","name":"primary"}`
	check(t, &fake{profiles: others, view: ready}, work, 0, done, saved)
	check(t, &fake{view: ready}, noSecret+" --secret secret_4", 0, done, saved)
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	const (
		// Someone pasted a token where its name belongs. No message may repeat it.
		pasted = noSecret + " --secret sk-ant-oat01-made-up-for-this-test-only"
		names  = "Secrets for claude-code: new, work\n"
		inUse  = "error: profile-exists: The LLM profile claude-code:"
		taken  = " exists already, with the secret new. Choose another name"
		free   = "primary" + taken + ": afakt llm profile create claude-code primary-3 --secret "
	)

	long := strings.Repeat("a", 62) // With "-2", it's too long.
	used := `{"provider":"claude-code","name":"primary","secretName":"new"},
		{"provider":"claude-code","name":"primary-2"},{"provider":"codex","name":"primary-3"},
		{"provider":"claude-code","name":"` + long + `","secretName":"new"}`
	down := cmdutil.NewCodeError("server-unreachable", "No server.")

	check(t, &fake{}, "claude primary", 1, `error: usage: unknown LLM provider "claude": use one`)
	check(t, &fake{}, "codex Primary", 1, `error: usage: invalid LLM profile name "Primary": use`)

	for _, step := range []string{"profiles", "secrets"} {
		check(t, &fake{failing: step, err: down}, work, 1, "error: server-unreachable: No server.")
	}

	check(t, &fake{profiles: used}, noSecret+" --secret secret_4", 1, inUse+free+"work\n")
	check(t, &fake{profiles: used}, pasted, 1, inUse+free+"SECRET\n")
	check(t, &fake{profiles: used}, "claude-code "+long, 1, inUse+long+taken+"\n")
	check(t, &fake{}, noSecret, 1, "error: secret-required: An LLM profile needs a saved secret: "+
		"afakt llm profile create claude-code primary --secret SECRET. "+names)
	check(t, &fake{}, pasted, 1,
		"error: secret-not-found: The server has no secret with that name or ID. "+names)
	check(t, &fake{}, "agy primary --secret chat", 1, "error: secret-type-mismatch: "+
		"The secret chat has the type codex-login, and agy needs agy-login. "+
		"The server has no usable secret for agy yet\n")
}

// Once the profile exists, or may exist, each failure says so.
func TestAfterCreate(t *testing.T) {
	t.Parallel()

	const view = "view of llm_profile_1"

	stopped := cmdutil.NewCodeError("server-stopped", "It may have saved it.")
	check(t, &fake{failing: "create", err: stopped}, work, 1,
		"error: server-stopped: the server has the secret work, and may have saved the LLM ", saved)
	check(t, &fake{failing: "create", err: context.Canceled}, work, 2,
		"error: interrupted: the server has the secret work, and may have saved the LLM ", saved)
	check(t, &fake{failing: view, err: stopped}, work, 1,
		"error: server-stopped: The "+unsure+". Don't create it again. ", saved)

	older := cmdutil.NewCodeError("version-mismatch", "Stop the server.")
	check(t, &fake{failing: view, err: older}, work, 1,
		"error: version-mismatch: the "+unsure+": Stop the server.\n", saved)

	check(t, &fake{failing: view, err: context.Canceled}, work, 2,
		"error: interrupted: the "+unsure, saved)
	check(t, &fake{view: `{"state":"not-loaded"}`}, work, 1, "error: not-loaded: "+exists, saved)

	//nolint:gosec // The keys are error codes.
	for reason, advice := range map[string]string{
		"secret-store-locked":      "Its secret is saved, but your keychain is locked. ",
		"secret-store-unanswered":  "Its secret is saved, but the keychain didn't answer in time. ",
		"secret-store-denied":      "macOS refused access to its secret. Restart the server, ",
		"secret-needs-rotation":    "Its secret no longer works, so sign in again. Use another name ",
		"secret-store-unavailable": "The server's log can say why\n",
	} {
		view := `{"state":"unavailable","stateReason":"` + reason + `"}`
		check(t, &fake{view: view}, work, 1,
			"error: "+reason+": "+exists+"it isn't ready. "+advice, saved)
	}
}

// The advice for a secret that no longer works leads to a new sign-in where the command
// can take one, and asks for a new secret elsewhere.
func TestSignInAgainAdvice(t *testing.T) {
	t.Parallel()

	for provider, advice := range map[string]string{
		"claude-code": "afakt llm profile create claude-code again-2\n",
		"agy":         "afakt llm profile create agy again-2\n",
		"codex":       "afakt llm profile create codex again-2 --secret NEW-SECRET\n",
	} {
		var out strings.Builder

		server := &person{
			view: `{"state":"needs-rotation","stateReason":"secret-missing"}`, profiles: "",
			typed: nil, sent: "",
			listed: `{"id":"s","name":"old","type":"` +
				string(llmprofile.Provider(provider).SecretType()) + `","state":"ready"}`,
		}
		err := create.Run(t.Context(), server, create.Options{
			Ref:    llmprofile.Ref{Provider: llmprofile.Provider(provider), Name: "again"},
			Secret: "old", Out: &out, ErrOut: &out, Prompter: server,
		})

		if text := fmt.Sprint(err, "\n"); !strings.Contains(text, "sign in again") ||
			!strings.Contains(text, advice) {
			t.Errorf("%s: %q lacks %q", provider, text, advice)
		}
	}
}

// A person has to learn about the window of macOS while it's open.
func TestSlowView(t *testing.T) {
	t.Parallel()

	//nolint:exhaustive // A time isn't an enumeration.
	for delay, want := range map[time.Duration]string{time.Second - 1: done, time.Second + 1: done + hint} {
		synctest.Test(t, func(t *testing.T) {
			check(t, &fake{view: ready, delay: delay}, work, 0, want, saved)
		})
	}
}

// person signs in at a terminal, to a server without a sign-in, and is that server too.
type person struct {
	fake

	paste, listed, question string //exhaustruct:optional // listed has the server's secrets.
	typed                   []byte // The memory of the hidden prompt.
	sent                    string // The new secret.
	skips                   string //exhaustruct:optional // Whether each request skips the check.
}

func (p *person) Secrets(context.Context) ([]factory.Secret, error) {
	return answer[[]factory.Secret](&p.fake, "secrets", "["+p.listed+"]")
}

func (p *person) PrepareSecret(_ context.Context, _, _ string, skip bool) (string, error) {
	p.skips += fmt.Sprint(skip, ",")

	return answer[string](&p.fake, "prepare", `""`)
}

func (p *person) CreateSecret(
	_ context.Context, name, kind string, data secret.Data, skip bool,
) (factory.Secret, error) {
	p.sent += name + " " + kind + " " + data.Text(secret.Type(kind).Field())
	p.skips += fmt.Sprint(skip, ",")

	return answer[factory.Secret](&p.fake, "check", `{"id":"secret_4","name":"`+name+`"}`)
}

func (p *person) Secret(_ context.Context, question string) (secret.Bytes, error) {
	p.question = question
	p.typed = []byte(cmp.Or(p.paste, pasted))
	_, err := answer[string](&p.fake, "ask", `""`)

	return secret.NewBytes(p.typed), err
}

// Whatever fails, nobody sees the token, and the person learns what's left to do.
func TestSignIn(t *testing.T) {
	t.Parallel()

	failed := func(code string) error { return cmdutil.NewCodeError(code, "It failed.") }
	causes := []error{
		nil, context.Canceled,
		failed("server-stopped"), failed("version-mismatch"), failed("value-refused"),
	}

	rapid.Check(t, func(run *rapid.T) {
		step := rapid.SampledFrom(strings.Fields("prepare ask check create")).Draw(run, "step")
		cause := rapid.SampledFrom(causes).Draw(run, "cause")

		var out strings.Builder

		//nolint:exhaustruct_v5 // The command fills the rest.
		person := &person{view: ready, failing: step, err: cause}
		err := create.Run(context.Background(), person, create.Options{
			Ref:    llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "primary"},
			Secret: "", Out: &out, ErrOut: &out, Prompter: person,
		})
		//nolint:exhaustruct_v5 // Plain text is the default.
		status, output := cmdutil.Exit(err, &out, cmdutil.OutputMode{}), out.String()
		has := func(text string) bool { return strings.Contains(output, text) }
		saved := has("✓ Saved") || step == "check" && !has("value-refused") // Or it may be.

		for wrong, found := range map[string]bool{
			"showed the token": has("oat01"),
			"sent something else": person.sent != "" &&
				person.sent != "claude-code-primary claude-code-oauth-token sk-ant-oat01-made-up",
			"skipped a check":       strings.Contains(person.skips, "true"),
			"wrong status":          (status == 0) != has(done) || (status == 2) != has("error: interrupted: "),
			"didn't say it's busy":  (person.sent != "") != has("so don't paste it again. Checking it"),
			"wrong about clipboard": (person.typed != nil) != has("in your clipboard"),
			"wrong about the list":  has("Claude may still list") != (status != 0 && person.typed != nil && !saved),
			"wrong about recovery":  has(recovery) != (status != 0 && saved),
		} {
			if found {
				run.Errorf("%s: %d, %q", wrong, status, output)
			}
		}
	})
}

// agyRequests is what the server has to get for a second agy profile: the secret, and
// whether each request skips the check.
func agyRequests(named bool, step, value string) (string, string) {
	switch {
	case named:
		return "", ""
	case step == "prepare", step == "ask":
		return "", "true,"
	}

	return "agy-second agy-login " + value, "true,true,"
}

// A new agy profile asks for a sign-in of its own, also while an older one would fit, such as
// after its access token ends. What the server gets is what agy wrote, and nobody sees it.
func TestAgySignIn(t *testing.T) {
	t.Parallel()

	failed := cmdutil.NewCodeError("value-invalid", "It failed.")
	states := rapid.SampledFrom([]string{"ready", "unchecked", "needs-rotation"})
	steps := rapid.SampledFrom(append(strings.Fields("prepare ask check"), ""))

	rapid.Check(t, func(run *rapid.T) {
		text := rapid.StringMatching(`[ -~é]{0,20}`).Draw(run, "text")
		value, err := json.Marshal(map[string]any{
			"token": map[string]string{"access_token": "marker", "unknown": text}, "new": text,
		})
		wrapped := string(value)

		for range rapid.IntRange(0, 3).Draw(run, "wraps") {
			at := rapid.IntRange(1, len(wrapped)-1).Draw(run, "at")
			wrapped = wrapped[:at] + "\r\n" + wrapped[at:]
		}

		state, step := states.Draw(run, "state"), steps.Draw(run, "step")
		named := rapid.Bool().Draw(run, "with --secret")

		var out strings.Builder

		//nolint:exhaustruct_v5 // The command fills the rest.
		person := &person{
			view: ready, profiles: `{"provider":"agy","name":"primary"}`,
			failing: step, err: failed, paste: wrapped,
			listed: `{"id":"old","name":"old","type":"agy-login","state":"` + state + `"}`,
		}
		opts := create.Options{
			Ref:    llmprofile.Ref{Provider: llmprofile.Agy, Name: "second"},
			Secret: "", Out: &out, ErrOut: &out, Prompter: person,
		}

		if named {
			opts.Secret = "old"
		}

		sent, skips := agyRequests(named, step, string(value))
		failure := create.Run(context.Background(), person, opts)
		output := out.String()
		got := fmt.Sprint(err, person.sent, person.skips, failure == nil,
			strings.Contains(output, "marker"), strings.Contains(output, "Nothing has checked"))

		want := fmt.Sprint(nil, sent, skips, named || step == "", false, !named && step == "")
		if got != want {
			run.Errorf("got %q, want %q, after %v and %q", got, want, failure, output)
		}
	})
}

// The line that the person gets signs in with agy, and prints the sign-in.
func TestAgyCommand(t *testing.T) {
	t.Parallel()

	person := &person{
		view: ready, profiles: `{"provider":"agy","name":"primary"}`, typed: nil, sent: "",
	}
	failure := create.Run(t.Context(), person, create.Options{
		Ref:    llmprofile.Ref{Provider: llmprofile.Agy, Name: "second"},
		Secret: "", Out: io.Discard, ErrOut: io.Discard, Prompter: person,
	})
	bin, err := filepath.Abs("testdata") // It has a made-up agy.
	_, line, found := strings.Cut(person.question, "\nsh -c ")
	line, _, _ = strings.Cut(line, "\n")

	err = errors.Join(failure, err)
	if err != nil || !found {
		t.Fatalf("no command in %q: %v", person.question, err)
	}

	shell := exec.CommandContext(t.Context(), "sh")
	shell.Stdin = strings.NewReader("sh -c " + line)
	shell.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "TMPDIR=" + t.TempDir()}
	out, err := shell.Output()

	if err != nil || string(out) != `{"token":"new","unified":true}`+"\n" {
		t.Errorf("the command printed %q: %v", out, err)
	}
}

func TestAgyRefusals(t *testing.T) {
	t.Parallel()

	taken := &fake{profiles: `{"provider":"agy","name":"primary","secretName":"old"}`}
	check(t, taken, "agy primary", 1, "error: profile-exists: The LLM profile agy:primary "+
		"exists already, with the secret old. Choose another name: "+
		"afakt llm profile create agy primary-2\n")
	check(t, &fake{}, "agy primary", 1,
		"error: no-terminal: A new agy profile needs a new sign-in. ")
}

// A paste that isn't UTF-8 goes to no server, which could only get it repaired.
func TestPasteNotUTF8(t *testing.T) {
	t.Parallel()

	for _, provider := range []llmprofile.Provider{llmprofile.ClaudeCode, llmprofile.Agy} {
		var out strings.Builder

		person := &person{view: ready, profiles: "", typed: nil, sent: "", paste: "made-up-\xff"}
		failure := create.Run(t.Context(), person, create.Options{
			Ref:    llmprofile.Ref{Provider: provider, Name: "primary"},
			Secret: "", Out: &out, ErrOut: &out, Prompter: person,
		})

		code, _ := cmdutil.ErrorCode(failure)
		if code != "value-invalid" || person.sent != "" ||
			strings.Contains(fmt.Sprint(failure, out.String()), "made-up") {
			t.Errorf("%s: %v, sent %q", provider, failure, person.sent)
		}
	}
}
