// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"strconv"
	"testing"
)

// After many instances and requests, nothing is left: not after done, not after
// a cut, and not for an instance that never had a request.
func TestInstanceRequestsLeaveNothing(t *testing.T) {
	t.Parallel()

	requests := NewInstanceRequests()
	commits := func(ctx context.Context, work func(context.Context) error) error { return work(ctx) }

	for n := range 1000 {
		instance := strconv.Itoa(n)
		ctx, done := requests.Enter(t.Context(), instance)
		_, afterCut := requests.Enter(t.Context(), instance+"-cut")
		_, stays := requests.Enter(t.Context(), instance+"-done")

		done()

		if ctx.Err() == nil {
			t.Fatal("a request that's done keeps its context")
		}

		for _, ends := range []string{instance + "-cut", instance + "-quiet"} {
			err := requests.InTx(t.Context(), commits, func(ctx context.Context) error {
				return NoteEnd(ctx, ends)
			})
			if err != nil {
				t.Fatal(err)
			}
		}

		if len(requests.open) != 1 {
			t.Fatalf("%d requests are open, want the one of %s-done", len(requests.open), instance)
		}

		afterCut()
		stays()
	}

	if len(requests.open) != 0 {
		t.Errorf("%d requests are left", len(requests.open))
	}
}
