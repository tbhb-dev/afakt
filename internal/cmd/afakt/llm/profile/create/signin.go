// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	kind     = string(secret.ClaudeCodeOAuthToken)
	question = "There's no Claude sign-in yet. To sign in, run this in another terminal, or on a " +
		"computer with a browser: claude setup-token\n" +
		"Paste the token (it stays hidden; press Enter after pasting, or Ctrl+D when done): "
)

// signIn gets one token from a person, and has the server save it.
type signIn struct {
	Options

	server factory.Server
	// The person may have a token to paste, and the server has it, or may have it.
	asked, saved bool
}

// run returns the saved secret. It first asks the server whether it could check and save a
// token, so the person learns about most errors before they sign in.
func (s *signIn) run(ctx context.Context) (factory.Secret, error) {
	var none factory.Secret

	if s.Prompter == nil {
		return none, failure("no-terminal", "There's no Claude sign-in yet. Only a person at a "+
			"terminal can sign in, without CI or another output format in the environment. A saved "+
			"secret needs no terminal%s", line(s.Ref, ""))
	}

	name := string(s.Ref.Provider) + "-" + s.Ref.Name

	_, err := s.server.PrepareSecret(ctx, name, kind, false)
	if err != nil {
		return none, errors.Join(err)
	}

	s.asked = true
	typed, err := s.Prompter.Secret(ctx, question)

	defer clear(typed)

	if err != nil {
		return none, errors.Join(err)
	}

	return s.save(ctx, name, typed)
}

// save has the server check and save the token. The token stays in the memory of the
// prompt, because each copy would be one more to clear.
func (s *signIn) save(ctx context.Context, name string, typed []byte) (factory.Secret, error) {
	s.say("Got the token, so don't paste it again. Checking it with one very short request to " +
		"Claude, which can take 2 minutes.")

	// claude can show the token on two lines, so a paste can have spaces inside.
	token := slices.DeleteFunc(typed, func(char byte) bool { return char <= ' ' })
	saved, err := s.server.CreateSecret(ctx, name, kind, token, false)

	code, coded := cmdutil.ErrorCode(err)
	unsure := []string{"server-stopped", "server-timeout", "server-error"}
	s.saved = !coded || slices.Contains(unsure, code)

	switch {
	case err != nil && s.saved:
		return saved, whole(fmt.Errorf("the server may have saved the token as %s. Once the server "+
			"runs, try%s (%w)", name, line(s.Ref, name), err))
	case err != nil:
		return saved, errors.Join(err)
	}

	s.say("✓ Claude accepts the token.\n✓ Saved in your keychain as \"" + name + "\".")

	return saved, nil
}

// remind says what the person still has to do about a token, also after an error.
func (s *signIn) remind() {
	if !s.asked {
		return
	}

	if !s.saved {
		s.say("If you made a token, Claude may still list it in your account's settings. Once " +
			"this command has ended, don't paste it here.")
	}

	s.say("A copied token is still in your clipboard, and in the window where claude showed it. " +
		"Copy something else, and close that window, when you're done.")
}

func (s *signIn) say(line string) { _, _ = fmt.Fprintln(s.ErrOut, line) }
