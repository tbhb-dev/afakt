// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package login signs af in with a one-time string.
package login

import (
	"context"
	"errors"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/authfailure"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const keyInFileEnv = "AFAKT_AF_KEY_IN_FILE"

type advice struct {
	program, admin string
	getenv         func(string) string
}

func exchangeError(ctx context.Context, opts advice, err error) error {
	create := opts.admin + " auth token create"
	login := opts.program + " auth login"

	switch {
	case errors.Is(err, identity.ErrAFUncertain):
		message := "The sign-in may have worked. Run " + login +
			" with the same string within five minutes, or get a new one with " + create + "."
		if ctx.Err() != nil {
			return &interrupted{message: message, hint: login}
		}

		return authfailure.Hinted("sign-in-unconfirmed", message, login)
	case ctx.Err() != nil:
		return new(cli.CancelError)
	default:
		return remoteFailure(opts, err)
	}
}

func remoteFailure(opts advice, err error) error {
	create := opts.admin + " auth token create"

	switch {
	case errors.Is(err, identity.ErrAFUntrusted):
		return authfailure.Hinted("server-untrusted",
			"The server failed the trust check. Get a fresh string with "+create+".", create)
	case errors.Is(err, identity.ErrAFBundle):
		return authfailure.Hinted("invalid-sign-in-string",
			"Get a new string with "+create+".", create)
	case errors.Is(err, identity.ErrAFRemoteToken):
		return authfailure.Hinted("invalid-token",
			"The token is invalid or expired. Run "+create+".", create)
	case errors.Is(err, identity.ErrAFRemoteTokenUsed):
		message := "Another sign-in used this token."
		if used, ok := errors.AsType[*identity.AFUsedTokenError](err); ok {
			message = "Another sign-in used token " + used.ID + "."
		}

		list := opts.admin + " auth token list"

		return authfailure.Hinted("token-used",
			message+" Check "+list+", then run "+create+".", list)
	case errors.Is(err, identity.ErrAFWhoami), errors.Is(err, identity.ErrAFAnswer):
		return authfailure.Hinted("invalid-sign-in-answer",
			"The server did not confirm a usable certificate. Get a fresh string with "+create+".",
			create)
	case errors.Is(err, identity.ErrAFRemoteRefused):
		return authfailure.Hinted("sign-in-refused",
			"The server refused the sign-in. Run "+create+".", create)
	case errors.Is(err, identity.ErrAFNoAnswer):
		return unavailable(opts)
	default:
		return explain(opts, err)
	}
}

func unavailable(opts advice) error {
	login := opts.program + " auth login"

	advice := "Check that the server is reachable and run " + login + " again."
	if opts.getenv("CODEX_SANDBOX_NETWORK_DISABLED") != "" {
		advice = "Run " + login + " outside the Codex sandbox."
	}

	return authfailure.Hinted("server-unavailable", advice, login)
}

type interrupted struct{ message, hint string }

func (e *interrupted) Error() string { return e.message }
func (e *interrupted) Hint() string  { return e.hint }
func (*interrupted) Unwrap() error   { return new(cli.CancelError) }

func explain(opts advice, err error) error {
	logout := opts.program + " auth logout"
	keyInFile := opts.program + " auth login --key-in-file"
	file := logout + ", then " + keyInFile + "."

	switch {
	case errors.Is(err, identity.ErrInWorkload):
		return cli.NewCodeError("in-workload", "A workload uses its own identity from the host.")
	case errors.Is(err, identity.ErrKeychainLocked):
		return authfailure.Hinted("keychain-locked",
			"Run security unlock-keychain, or "+file, "security unlock-keychain")
	case errors.Is(err, identity.ErrKeychainDenied):
		return authfailure.Hinted("keychain-denied",
			"Use a signed release of af, or run "+file, logout)
	case errors.Is(err, identity.ErrNoLocalKeyStore):
		return authfailure.Hinted("no-key-store",
			"Sign in with --key-in-file or "+keyInFileEnv+"=true. Run "+logout+" first if needed.",
			keyInFile)
	case errors.Is(err, identity.ErrKeyInSystemStore):
		return authfailure.Hinted("key-in-system-store",
			"The key is in the system store. Run "+logout+" first.", logout)
	case errors.Is(err, identity.ErrKeyUnreadable):
		name := strings.TrimPrefix(err.Error(), identity.ErrKeyUnreadable.Error()+": ")

		return authfailure.Hinted("key-unreadable",
			authfailure.CleanText(name)+". Run "+logout+" and sign in again.", logout)
	case errors.Is(err, identity.ErrNotSignedIn):
		create := opts.admin + " auth token create"

		return authfailure.Hinted("not-signed-in",
			"Get a new string with "+create+".", create)
	case errors.Is(err, identity.ErrBrokenSignIn):
		return authfailure.BrokenSignIn(opts.program)
	default:
		return cli.NewCodeError(
			"local-sign-in-failed",
			"Check access to the sign-in folder and key store.",
		)
	}
}
