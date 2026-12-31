// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlink

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// ErrAccess is the error for an [Access] that lacks a part or has a wrong one. It doesn't quote any of it.
var ErrAccess = errors.New("the server's address, trust bundle, or a token isn't valid")

// Token is the token for one service of the server.
type Token struct {
	Value spiffe.Secret
	// Left is how long the token works, counted from when it arrives, so no clock has to agree with the server's.
	Left time.Duration
}

// Access is what a proxy needs to reach the server. Each new one replaces the last one as a whole. There's no place for
// the token of the workload API, which only the supervisor may have.
type Access struct {
	// Origin is the server's address, such as https://workload-api.example.com:8443.
	Origin string
	// Bundle has the authority that the server's certificate has to be from.
	Bundle spiffe.Bundle
	// LLM is the token for model requests, and API the one for the REST API. A workload may lack either.
	LLM, API *Token
}

// Address is where to connect for the server's origin, as HOST:PORT.
func (a Access) Address() (string, error) {
	origin, err := a.origin()
	if err != nil {
		return "", err
	}

	port := origin.Port()
	if port == "" {
		port = "443"
	}

	return net.JoinHostPort(origin.Hostname(), port), nil
}

func (a Access) origin() (*url.URL, error) {
	origin, err := url.Parse(a.Origin)
	if err != nil || origin.Hostname() == "" ||
		a.Origin != (&url.URL{Scheme: "https", Host: origin.Host}).String() {
		return nil, ErrAccess
	}

	return origin, nil
}

// Check says whether each part is there and has a form that a request can have.
func (a Access) Check() error {
	_, err := a.origin()
	if err != nil || len(a.Bundle.Authorities()) == 0 {
		return ErrAccess
	}

	for _, token := range a.tokens() {
		value := token.Value.Reveal()
		if value == "" || len(value) > spiffe.MaxProofBytes ||
			strings.ContainsFunc(value, func(r rune) bool { return r <= ' ' || r > '~' }) {
			return ErrAccess
		}
	}

	return nil
}

// tokens has the tokens that are there, by their service.
func (a Access) tokens() map[spiffe.Service]Token {
	present := map[spiffe.Service]Token{}

	for service, token := range map[spiffe.Service]*Token{
		spiffe.ServiceLLM: a.LLM, spiffe.ServiceAPI: a.API,
	} {
		if token != nil {
			present[service] = *token
		}
	}

	return present
}
