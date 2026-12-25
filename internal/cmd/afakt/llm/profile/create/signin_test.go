// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	prepare = "prepare"
	pasted  = " sk-ant-oat01-made-\r\n up " // claude can show a token on two lines.
	works   = "Run this in another terminal, or on a computer with a browser: claude setup-token\n" +
		"Checking the token with one very short request to Claude. This can take 2 minutes.\n" +
		"✓ Claude accepts the token.\n" +
		"✓ Saved in your keychain as \"claude-code-primary\". It ends around December 23, 2027.\n" +
		"The token is still in your clipboard, and in the window where claude showed it. " +
		"Copy something else, and close that window, when you're done.\n"
)

// person signs in at a terminal, to a server without a sign-in, and is that server too.
type person struct {
	fake

	step, code, paste string // One step fails with an error, unless its code is empty.
	watched, wrong    bool   // wrong: a request ran during a watch, or a question without one.
	typed             []byte // The memory of the hidden prompt.
	sent              string // The new secret.
}

func (p *person) Watch(ctx context.Context) (context.Context, context.CancelFunc) {
	p.watched = true

	return ctx, func() { p.watched = false }
}

func (p *person) Secrets(context.Context) ([]factory.Secret, error) {
	return answer[[]factory.Secret](&p.fake, "secrets", `[{"name":"claude-code-primary-2"}]`)
}

func (p *person) PrepareSecret(context.Context, string, string, bool) (string, error) {
	return "/unused", p.fails(prepare, false)
}

func (p *person) CreateSecret(
	_ context.Context, name, kind string, value []byte, _ bool,
) (factory.Secret, error) {
	p.sent += name + " " + kind + " " + string(value)
	record, _ := answer[factory.Secret](&p.fake, "new", `{"id":"secret_4","name":"`+name+
		`","expires_at":"2027-12-23T10:00:00Z"}`)

	return record, p.fails("check", false)
}

func (p *person) CreateLLMProfile(ctx context.Context, kind, name, id string) (profile, error) {
	made, _ := p.fake.CreateLLMProfile(ctx, kind, name, id)

	return made, p.fails("profile", false)
}

func (p *person) Confirm(context.Context, string, bool) (bool, error) {
	return p.step != "refuse", p.fails("confirm", true)
}

func (p *person) Secret(context.Context, string) ([]byte, error) {
	p.typed = append(p.typed, p.paste...)

	return p.typed, p.fails("prompt", true)
}

// fails returns the error of a step. waits says that the step is a question.
func (p *person) fails(step string, waits bool) error {
	p.wrong = p.wrong || p.watched != waits

	switch {
	case step != p.step || p.code == "":
		return nil
	case p.code == "interrupted":
		return context.Canceled
	default:
		return cmdutil.NewCodeError(p.code, "It failed.") //nolint:wrapcheck // As from a server.
	}
}

// signIn runs the command for a person. If step is "nobody", there's no terminal.
func signIn(step, code, paste string) (*person, int, string) {
	var deps factory.Factory

	//nolint:exhaustruct_v5 // The command fills the rest.
	person := &person{view: ready, step: step, code: code, paste: paste}
	deps.Server, deps.Prompter, deps.Interactive = person, person, step != "nobody"
	status, output := execute(context.Background(), deps, noSecret)

	return person, status, output
}

func TestSignIn(t *testing.T) {
	t.Parallel()

	for _, test := range [][3]string{
		{"", "", done + works},
		{"refuse", "", "error: interrupted: interrupted\n"},
		{"nobody", "", "error: no-terminal: There's no Claude sign-in yet, and only a person "},
		{prepare, "tool-missing", "failed. Install it: curl -fsSL https://claude.ai/install.sh | "},
		{prepare, "secret-exists", ": afakt llm profile create claude-code primary-3\n"},
		{prepare, "secret-store-locked", "the question on this Mac's screen with Always Allow"},
		{"prompt", "secret-too-large", "failed. Copy the whole token, and run this command again\n"},
		{"check", "server-stopped", "server may have saved the token as claude-code-primary: It "},
		{"profile", "server-stopped", "claude-code primary --secret claude-code-primary\n"},
	} {
		_, status, output := signIn(test[0], test[1], pasted)
		if !strings.Contains(output, test[2]) || (status == 0) != (test[0] == "") {
			t.Errorf("%q: %d, %q", test, status, output)
		}
	}
}

// Whatever fails, nobody sees the token, and the person learns what's left to do.
func TestSignInEnds(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		pick := func(from ...string) string { return rapid.SampledFrom(from).Draw(run, "pick") }
		person, status, output := signIn(
			pick(prepare, "confirm", "prompt", "check", "profile"),
			pick("", "value-refused", "interrupted", "server-stopped", "internal-error"),
			pick(pasted, pasted, " "),
		)
		has := func(text string) bool { return strings.Contains(output, text) }
		saved := has("✓ Saved") || has("may have saved the token as claude-code-primary")

		for wrong, found := range map[string]bool{
			"showed the token":  has("oat01"),
			"kept the token":    len(bytes.Trim(person.typed, "\x00")) > 0,
			"watched a request": person.wrong,
			"sent something else": person.sent != "" &&
				person.sent != "claude-code-primary claude-code-oauth-token sk-ant-oat01-made-up",
			"wrong status":          (status == 0) != has(done) || (status == 2) != has("error: interrupted: "),
			"wrong about clipboard": (person.sent != "") != has("in your clipboard"),
			"wrong about the list":  (person.sent != "" && !saved) != has("Claude may still list"),
			"wrong about pasting":   (person.typed != nil && !saved) != has("after this line"),
			"forgot the secret":     has("✓ Saved") && status != 0 && !has("the secret claude-code-primary"),
		} {
			if found {
				run.Errorf("%s: %d, %q", wrong, status, output)
			}
		}
	})
}
