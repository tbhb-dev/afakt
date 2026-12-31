// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The identity's requests for tokens to the workload API, and what the answers say.

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	// maxLifetime is the longest lifetime of a token that an answer can have, as the API's schema says.
	maxLifetime = 24 * time.Hour
)

// None of these quotes a token or an answer.
var (
	errRefused = errors.New("the server refused the supervisor's token")
	errAnswer  = errors.New("the server's answer isn't one to a request for tokens")
	errStatus  = errors.New("the server refused the request for tokens")
)

// answer is what a request for a token came to.
type answer struct {
	audience workload.Audience
	token    serverlink.Token
	bundle   spiffe.Bundle
	err      error
}

// readAnswer is what an answer of the server says about a request for a token.
func readAnswer(status int, body []byte, asked Grant, audience workload.Audience) answer {
	got := answer{
		audience: audience, token: serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		bundle: spiffe.Bundle{}, err: nil,
	}

	switch {
	case status == http.StatusOK:
		got.token, got.bundle, got.err = readTokens(body, asked, audience)
	case status == http.StatusUnauthorized:
		got.err = errRefused
	case status == http.StatusForbidden && saysEnded(body):
		got.err = ErrInstanceEnded
	default:
		got.err = fmt.Errorf("%w with status %d", errStatus, status)
	}

	return got
}

// saysEnded says whether a refusal means that the instance is over. The workload API answers InstanceNotCurrent for an
// instance that has ended or has a newer one.
func saysEnded(body []byte) bool {
	var problem workload.Error

	err := json.Unmarshal(body, &problem)
	if err != nil {
		return false
	}

	switch problem.Code {
	case "InstanceEnded", "InstanceSuperseded", "InstanceNotCurrent":
		return true
	default:
		return false
	}
}

// readTokens takes the one token and the trust bundle out of an answer.
func readTokens(
	body []byte, asked Grant, audience workload.Audience,
) (serverlink.Token, spiffe.Bundle, error) {
	var (
		said workload.TokenAnswer
		none serverlink.Token
	)

	err := json.Unmarshal(body, &said)
	if err != nil || len(said.Tokens) != 1 || said.Tokens[0].Audience != audience {
		return none, spiffe.Bundle{}, errAnswer
	}

	bundle, err := spiffe.ParseBundle(asked.Bundle.TrustDomain(), said.TrustBundle)
	if err != nil {
		return none, spiffe.Bundle{}, errAnswer
	}

	seconds := said.Tokens[0].ExpiresInSeconds
	if seconds < 1 || seconds > int(maxLifetime/time.Second) {
		return none, spiffe.Bundle{}, errAnswer
	}

	token := serverlink.Token{
		Value: spiffe.NewSecret(string(said.Tokens[0].Token)),
		Left:  time.Duration(seconds) * time.Second,
	}

	err = Grant{Token: token, Bundle: bundle, Origin: asked.Origin}.check()
	if err != nil {
		return none, spiffe.Bundle{}, errAnswer
	}

	return token, bundle, nil
}
