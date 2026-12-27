// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package network_test

import (
	"errors"
	"fmt"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/network"
)

var errLookup = errors.New("no interfaces")

// Only the exact names on port 443 lead to the model proxy. No spelling of a token
// host leads outside, unless the proxy doesn't answer for it.
func TestTokenCasePortDot(t *testing.T) {
	t.Parallel()

	const model, token = network.ModelName, network.AgyOAuthHost

	for _, test := range []struct {
		name       string
		port       uint16
		agy, other network.Route // with agy's token host, and without one
	}{
		{model, 443, network.Model, network.Model},
		{model, 80, network.Outside, network.Outside},
		{"LLM.afakt.internal", 443, network.Outside, network.Outside},
		{model + ".", 443, network.Outside, network.Outside},
		{"api.afakt.internal", 443, network.Outside, network.Outside},
		{token, 443, network.Model, network.Outside},
		{token, 80, network.Nowhere, network.Outside},
		{token + ".", 443, network.Nowhere, network.Outside},
		{"OAuth2.googleapis.com", 443, network.Nowhere, network.Outside},
		{"OAUTH2.GOOGLEAPIS.COM.", 80, network.Nowhere, network.Outside},
		{token + "..", 443, network.Outside, network.Outside},
		{"example.com", 443, network.Outside, network.Outside},
	} {
		agy := network.RouteTo(test.name, test.port, token)
		other := network.RouteTo(test.name, test.port)

		if agy != test.agy || other != test.other {
			t.Errorf("%s:%d: got %d with agy and %d without, want %d and %d",
				test.name, test.port, agy, other, test.agy, test.other)
		}
	}
}

// A caller finds the kind, the denial, and the cause, however often the refusal is wrapped.
func TestRefusal(t *testing.T) {
	t.Parallel()

	reason := fmt.Errorf("%w: 10.0.0.1: list the networks: %w", network.ErrDenied, errLookup)
	err := fmt.Errorf(
		"connect to a.example: %w",
		&network.DeniedError{Kind: "private address", Reason: reason},
	)

	refusal, ok := errors.AsType[*network.DeniedError](err)
	if !ok || refusal.Kind != "private address" || refusal.Error() != reason.Error() {
		t.Errorf("got the refusal %v", refusal)
	}

	if !errors.Is(err, network.ErrDenied) || !errors.Is(err, errLookup) ||
		errors.Is(err, network.ErrInvalidTarget) {
		t.Errorf("%v doesn't wrap exactly the denial and its cause", err)
	}
}
