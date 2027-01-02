// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package login

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/authfailure"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	testProgram = "af-next"
	testAdmin   = "afakt-next"
	createCmd   = testAdmin + " auth token create"
	loginCmd    = testProgram + " auth login"
	logoutCmd   = testProgram + " auth logout"
)

func TestSignInAdvice(t *testing.T) {
	t.Parallel()

	opts := advice{program: testProgram, admin: testAdmin, getenv: func(name string) string {
		if name == "CODEX_SANDBOX_NETWORK_DISABLED" {
			return "1"
		}

		return ""
	}}

	for _, trial := range []struct {
		cause error
		code  string
		text  string
		hint  string
	}{
		{identity.ErrAFUncertain, "sign-in-unconfirmed", "within five minutes", loginCmd},
		{identity.ErrAFUntrusted, "server-untrusted", createCmd, createCmd},
		{identity.ErrAFBundle, "invalid-sign-in-string", createCmd, createCmd},
		{identity.ErrAFRemoteToken, "invalid-token", createCmd, createCmd},
		{identity.ErrAFRemoteTokenUsed, "token-used", "afakt-next auth token list", "afakt-next auth token list"},
		{identity.ErrAFWhoami, "invalid-sign-in-answer", createCmd, createCmd},
		{identity.ErrAFRemoteRefused, "sign-in-refused", createCmd, createCmd},
		{identity.ErrAFNoAnswer, "server-unavailable", "outside the Codex sandbox", loginCmd},
		{identity.ErrKeychainLocked, "keychain-locked", "security unlock-keychain", "security unlock-keychain"},
		{identity.ErrKeychainDenied, "keychain-denied", "signed release of af", logoutCmd},
		{identity.ErrNoLocalKeyStore, "no-key-store", "AFAKT_AF_KEY_IN_FILE=true", loginCmd + " --key-in-file"},
		{identity.ErrKeyInSystemStore, "key-in-system-store", logoutCmd, logoutCmd},
		{identity.ErrKeyUnreadable, "key-unreadable", logoutCmd, logoutCmd},
		{identity.ErrNotSignedIn, "not-signed-in", createCmd, createCmd},
		{identity.ErrBrokenSignIn, "broken-sign-in", loginCmd, loginCmd},
		{identity.ErrInWorkload, "in-workload", "its own identity from the host", ""},
	} {
		err := exchangeError(t.Context(), opts, trial.cause)
		code, _ := cli.ErrorCode(err)

		if code != trial.code || !strings.Contains(err.Error(), trial.text) ||
			cli.Hint(err) != trial.hint {
			t.Errorf(
				"message for %v: got %v (hint %q), want %q, %q, and hint %q",
				trial.cause, err, cli.Hint(err), trial.code, trial.text, trial.hint,
			)
		}
	}
}

func TestWindowsPathAndEscaping(t *testing.T) {
	t.Parallel()

	opts := advice{
		program: testProgram, admin: testAdmin, getenv: func(string) string { return "" },
	}

	const winPath = `C:\Users\alice\AppData\Local\afakt\af\af.key`

	cause := fmt.Errorf("%w: %s\x1b[31m\xff", identity.ErrKeyUnreadable, winPath)

	winErr := exchangeError(t.Context(), opts, cause)
	if !strings.Contains(winErr.Error(), winPath) || strings.Contains(winErr.Error(), `\\`) ||
		strings.Contains(winErr.Error(), "\x1b") || !strings.Contains(winErr.Error(), `\xff`) {
		t.Errorf("windows path error = %q", winErr.Error())
	}

	if cli.Hint(authfailure.Hinted("plain-code", "msg", "")) != "" {
		t.Error("empty hint produced a non-empty hint")
	}
}

func TestUsedTokenIDAndInterruption(t *testing.T) {
	t.Parallel()

	const spent = "af_token_01kc000000e008000000000001"

	opts := advice{
		program: testProgram, admin: testAdmin, getenv: func(string) string { return "" },
	}

	used := exchangeError(t.Context(), opts, &identity.AFUsedTokenError{ID: spent})
	if !strings.Contains(used.Error(), "Another sign-in used token "+spent) {
		t.Errorf("public token ID missing from %v", used)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := exchangeError(ctx, opts, identity.ErrAFUncertain)
	if !cli.Interrupted(err) || !strings.Contains(err.Error(), "may have worked") ||
		cli.Hint(err) != loginCmd {
		t.Errorf("interrupted login: %v (hint %q)", err, cli.Hint(err))
	}
}
