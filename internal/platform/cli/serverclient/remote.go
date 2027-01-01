// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverclient

import (
	"errors"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	login      = "af auth login"
	signInHelp = "On the server run afakt auth token create, then run " + login + " here."
)

// NotSignedIn reports a missing or rejected sign-in.
func NotSignedIn() error {
	return cli.CredentialsError("not-signed-in", "Sign in to use the server. "+signInHelp+
		" On the server's computer you can also use --socket.", login)
}

func (s *Session) connectionFailure(err error) error {
	if s.remoteAddress != "" {
		failure := remoteFailure(s.remoteAddress, err)
		if failure != nil {
			return failure
		}
	}

	if _, disabled := s.process.LookupEnv("CODEX_SANDBOX_NETWORK_DISABLED"); s.remote != nil &&
		disabled && errors.Is(err, sdk.ErrUnreachable) {
		return cli.NewCodeError("server-unreachable", "Couldn't connect to the server. "+
			"Run af outside the sandbox.")
	}

	return nil
}

func remoteFailure(address string, err error) error {
	proof, refused := errors.AsType[*spiffe.RefusalError](err)
	answer, answered := errors.AsType[*sdk.Error](err)
	cut, incomplete := errors.AsType[*sdk.CutAnswerError](err)

	switch {
	case errors.Is(err, sdk.ErrCredentialsExpired):
		message := "Your sign-in to " + address + " ended. " + signInHelp
		if errors.Is(err, sdk.ErrStreamCredentialsExpired) {
			message += " The run continues on the server."
		}

		return cli.CredentialsError("sign-in-expired", message, login)
	case answered && answer.Status == http.StatusUnauthorized,
		incomplete && cut.Status == http.StatusUnauthorized:
		return NotSignedIn()
	case refused && (proof.Check == spiffe.CheckCertificate || proof.Check == spiffe.CheckSubject):
		return cli.NewCodeError("server-untrusted", "The server's certificate doesn't match "+
			"the saved server identity or trust bundle. "+signInHelp)
	}

	return nil
}
