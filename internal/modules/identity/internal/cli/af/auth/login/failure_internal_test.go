// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package login

import (
	"context"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestSignInAdvice(t *testing.T) {
	t.Parallel()

	var opts advice

	opts.program, opts.admin = "af-next", "afakt-next"

	const create = "afakt-next auth token create"

	opts.getenv = func(name string) string {
		if name == "CODEX_SANDBOX_NETWORK_DISABLED" {
			return "1"
		}

		return ""
	}

	for _, trial := range []struct {
		cause error
		code  string
		text  string
	}{
		{identity.ErrAFUncertain, "sign-in-unconfirmed", "within five minutes"},
		{identity.ErrAFUntrusted, "server-untrusted", create},
		{identity.ErrAFBundle, "invalid-sign-in-string", create},
		{identity.ErrAFRemoteToken, "invalid-token", create},
		{identity.ErrAFRemoteTokenUsed, "token-used", "afakt-next auth token list"},
		{identity.ErrAFWhoami, "invalid-sign-in-answer", create},
		{identity.ErrAFRemoteRefused, "sign-in-refused", create},
		{identity.ErrAFNoAnswer, "server-unavailable", "outside the Codex sandbox"},
		{identity.ErrKeychainLocked, "keychain-locked", "security unlock-keychain"},
		{identity.ErrKeychainDenied, "keychain-denied", "signed release of af"},
		{identity.ErrNoLocalKeyStore, "no-key-store", "AFAKT_AF_KEY_IN_FILE=true"},
		{identity.ErrKeyInSystemStore, "key-in-system-store", "af-next auth logout"},
		{identity.ErrKeyUnreadable, "key-unreadable", "af-next auth logout"},
		{identity.ErrNotSignedIn, "not-signed-in", create},
		{identity.ErrBrokenSignIn, "broken-sign-in", "af-next auth login"},
		{identity.ErrInWorkload, "in-workload", "its own identity from the host"},
	} {
		err := exchangeError(t.Context(), opts, trial.cause)
		code, _ := cli.ErrorCode(err)

		if code != trial.code || !strings.Contains(err.Error(), trial.text) {
			t.Errorf(
				"message for %v: got %v, want %q and %q",
				trial.cause,
				err,
				trial.code,
				trial.text,
			)
		}
	}
}

func TestUsedTokenIDAndInterruption(t *testing.T) {
	t.Parallel()

	const spent = "af_token_01kc000000e008000000000001"

	opts := advice{
		program: "af-next", admin: "afakt-next", getenv: func(string) string { return "" },
	}

	used := exchangeError(t.Context(), opts, &identity.AFUsedTokenError{ID: spent})
	if !strings.Contains(used.Error(), "Another sign-in used token "+spent) {
		t.Errorf("public token ID missing from %v", used)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := exchangeError(ctx, opts, identity.ErrAFUncertain)
	if !cli.Interrupted(err) || !strings.Contains(err.Error(), "may have worked") {
		t.Errorf("interrupted login: %v", err)
	}
}
