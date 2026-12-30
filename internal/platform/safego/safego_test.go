// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package safego_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/safego"
)

var errBoom = errors.New("boom")

func TestRunReturnsValueAndError(t *testing.T) {
	t.Parallel()

	got, err := safego.Run(t.Context(), func(context.Context) (int, error) {
		return 7, nil
	})
	if err != nil || got != 7 {
		t.Fatalf("got (%d, %v), want (7, nil)", got, err)
	}

	_, err = safego.Run(t.Context(), func(context.Context) (int, error) {
		return 0, errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("got %v, want %v", err, errBoom)
	}
}

func TestRunRecoversPanicAndCancelsContext(t *testing.T) {
	t.Parallel()

	_, err := safego.Run(t.Context(), func(ctx context.Context) (int, error) {
		safego.Go(ctx, func() { panic("secret") })
		<-ctx.Done()

		return 0, nil
	})
	if !errors.Is(err, safego.ErrPanic) {
		t.Fatalf("got %v, want %v", err, safego.ErrPanic)
	}
}

func TestRunStopsWaitingWhenContextEnds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan struct{})
	release := make(chan struct{})

	defer close(release)

	_, err := safego.Run(ctx, func(context.Context) (int, error) {
		close(started)
		cancel()
		<-release

		return 1, nil
	})

	<-started

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want %v", err, context.Canceled)
	}
}

func TestGoPanicsWithoutRunContext(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()

	safego.Go(t.Context(), func() {})
}

func TestPlaceReportsCallerAndFallback(t *testing.T) {
	t.Parallel()

	if got := safego.Place(); got != "unknown" {
		t.Fatalf("got %q without panic, want unknown", got)
	}

	var place string

	func() {
		defer func() {
			if recover() != nil {
				place = safego.Place()
			}
		}()

		panic("boom")
	}()

	if !strings.Contains(place, "safego_test.go") {
		t.Fatalf("got %q, want caller location", place)
	}
}
