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
