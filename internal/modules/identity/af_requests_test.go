// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity_test

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

// An end reaches the requests of its sign-in with another key, and no other one.
func TestAFRequestsEnd(t *testing.T) {
	t.Parallel()

	var requests identity.AFRequests

	requests.End("a", "")

	enter := func(afID, key string) context.Context {
		ctx, done := requests.Enter(t.Context(), afID, key)
		t.Cleanup(done)

		return ctx
	}
	old, current, other := enter("a", "1"), enter("a", "2"), enter("b", "1")
	ended := func(ctx context.Context) bool {
		return errors.Is(context.Cause(ctx), identity.ErrAFSignInEnded)
	}

	requests.End("a", "2")

	if !ended(old) || current.Err() != nil || other.Err() != nil {
		t.Errorf("another key: %v, %v, %v", old.Err(), current.Err(), other.Err())
	}

	requests.End("a", "")

	if !ended(current) || other.Err() != nil {
		t.Errorf("no sign-in: %v, %v", current.Err(), other.Err())
	}
}

// A request that's done is no longer open, and its context has no such cause.
func TestAFRequestsDone(t *testing.T) {
	t.Parallel()

	var requests identity.AFRequests

	ctx, done := requests.Enter(t.Context(), "a", "1")

	done()
	requests.End("a", "")

	if !errors.Is(context.Cause(ctx), context.Canceled) {
		t.Error(context.Cause(ctx))
	}
}
