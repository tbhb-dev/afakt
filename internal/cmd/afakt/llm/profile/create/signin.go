// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	kind     = string(secret.ClaudeCodeOAuthToken)
	maxName  = 48 // Leaves room for claude-code- and a number in a secret's 63 characters.
	question = "Paste the token (it stays hidden; press Enter after pasting, or Ctrl+D when done): "
)

// signIn gets one token from a person, and has the server save it. While it waits for the
// person, it watches the server, but never during a request.
type signIn struct {
	Options

	server factory.Server
	// The person may have a token to paste, they pasted one, and the server has it, or may
	// have it.
	asked, pasted, saved bool
}

func secretName(ref llmprofile.Ref) string { return string(ref.Provider) + "-" + ref.Name }

// run returns the saved secret. used has the names of the server's profiles and secrets.
func (s *signIn) run(ctx context.Context, used map[string]string) (factory.Secret, error) {
	var found factory.Secret

	err := s.prepare(ctx, used)
	if err == nil {
		err = s.confirm(ctx)
	}

	if err == nil {
		found, err = s.save(ctx)
	}

	return found, explain(err)
}

// prepare asks the server whether it could check and save a token. So the person learns
// about most errors before they sign in.
func (s *signIn) prepare(ctx context.Context, used map[string]string) error {
	if !s.Interactive {
		return failure("no-terminal", "There's no Claude sign-in yet, and only a person at a "+
			"terminal can sign in. A saved secret needs no terminal%s", line(s.Ref, ""))
	}

	_, err := s.server.PrepareSecret(ctx, secretName(s.Ref), kind, false)

	code, _ := cmdutil.ErrorCode(err)
	if code != "secret-exists" && code != "invalid-name" {
		return errors.Join(err)
	}

	other := s.Ref
	other.Name = other.Name[:min(len(other.Name), maxName)]

	return failure(code, "The new secret can't have the name %s. Choose another one for the "+
		"profile: %s", secretName(s.Ref), command(next(other, used)))
}

func (s *signIn) confirm(ctx context.Context) error {
	watched, stop := s.server.Watch(ctx)
	defer stop()

	yes, err := s.Prompter.Confirm(watched, "There's no Claude sign-in yet. Sign in now?", true)

	switch {
	case err != nil:
		return errors.Join(err)
	case !yes:
		return new(cmdutil.CancelError)
	}

	s.say("Run this in another terminal, or on a computer with a browser: claude setup-token")

	return nil
}

// save asks for the token, has the server check and save it, and clears it. The token stays
// in the memory of the prompt, because each copy would be one more to clear.
func (s *signIn) save(ctx context.Context) (factory.Secret, error) {
	var saved factory.Secret

	s.asked = true
	watched, stop := s.server.Watch(ctx)
	typed, err := s.Prompter.Secret(watched, question)

	defer clear(typed)

	stop()

	// claude can show the token on two lines, so a paste can have spaces inside.
	token := slices.DeleteFunc(typed, func(char byte) bool { return char <= ' ' })
	s.pasted = err == nil && len(token) > 0

	switch {
	case err != nil:
		return saved, errors.Join(err)
	case !s.pasted:
		return saved, failure("value-invalid", "There was no token")
	}

	s.say("Checking the token with one very short request to Claude. This can take 2 minutes.")

	name := secretName(s.Ref)
	saved, err = s.server.CreateSecret(ctx, name, kind, token, false)

	code, coded := cmdutil.ErrorCode(err)
	unsure := []string{"server-stopped", "server-timeout", "server-error"}
	s.saved = !coded || slices.Contains(unsure, code)

	switch {
	case err != nil && s.saved:
		return saved, fmt.Errorf("the server may have saved the token as %s: %w", name, err)
	case err != nil:
		return saved, errors.Join(err)
	}

	ends := ""

	if saved.ExpiresAt != nil {
		when, _ := time.Parse(time.RFC3339, *saved.ExpiresAt)
		ends = when.Format(" It ends around January 2, 2006.")
	}

	s.say("✓ Claude accepts the token.\n✓ Saved in your keychain as \"" + name + "\"." + ends)

	return saved, nil
}

// remind says what the person still has to do about a token, also after an error.
func (s *signIn) remind() {
	if s.asked && !s.saved {
		s.say("This command no longer reads a token. If you paste one after this line, make a " +
			"new one: claude setup-token")
	}

	if s.pasted && !s.saved {
		s.say("Claude may still list this sign-in in your account's settings.")
	}

	if s.pasted {
		s.say("The token is still in your clipboard, and in the window where claude showed it. " +
			"Copy something else, and close that window, when you're done.")
	}
}

func (s *signIn) say(line string) { _, _ = fmt.Fprintln(s.ErrOut, line) }

// explain adds to a coded error what the person can do about it.
func explain(err error) error {
	code, coded := cmdutil.ErrorCode(err)
	if err == nil || !coded {
		return err
	}

	const (
		wrong    = ". Copy the whole token, and run this command again"
		keychain = ". Unlock your keychain, or answer the question on this Mac's screen with " +
			"Always Allow, and run this command again"
	)

	return failure(code, "%s%s", strings.TrimSuffix(err.Error(), "."), map[string]string{
		"value-invalid":       wrong,
		"value-refused":       wrong,
		"secret-too-large":    wrong,
		"tool-missing":        ". Install it: curl -fsSL https://claude.ai/install.sh | bash",
		"tool-untested":       ". Install a version that fits, and run this command again",
		"check-failed":        ". Run this command again later, with the same token",
		"timeout":             ". Run this command again later",
		"secret-store-locked": keychain,
		"secret-store-denied": keychain,
	}[code])
}
