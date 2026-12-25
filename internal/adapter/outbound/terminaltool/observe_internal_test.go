// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool

import (
	"context"
	"errors"
	"os"
	"testing"
	"testing/synctest"

	"pgregory.net/rapid"
)

var errTest = errors.New("test error")

func TestChildObservationError(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		steps := rapid.SliceOfN(rapid.IntRange(0, 2), 1, 6).Draw(rt, "steps")
		cancelAt := rapid.IntRange(-1, len(steps)).Draw(rt, "cancelAt")
		waitErr := rapid.SampledFrom([]error{nil, errTest}).Draw(rt, "waitErr")

		checkObservation(t, steps, cancelAt, waitErr)
	})
}

func TestRunStopExit(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		endAt := rapid.IntRange(1, 6).Draw(rt, "endAt")
		checkObservation(t, append(make([]int, endAt-1), 1), -1, nil)
	})
}

func checkObservation(t *testing.T, steps []int, cancelAt int, waitErr error) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)

		if cancelAt == 0 {
			cancel(context.Canceled)
		}

		signals, calls := make(chan os.Signal, 1), 0

		var wantErr error

		gotObs := observeChild(ctx, nil, signals, func(*os.Process) (bool, error) {
			if calls >= len(steps) {
				return true, nil
			}

			step := steps[calls]
			calls++

			if cancelAt == calls {
				cancel(context.Canceled)
			}

			return stepResult(step, signals, cancelAt != calls, &wantErr)
		})

		_, got := runResult(ctx, gotObs, waitErr)
		if !errors.Is(gotObs, wantErr) || (wantErr != nil && !errors.Is(got, wantErr)) ||
			(cancelAt >= 0 && cancelAt <= calls && !errors.Is(got, context.Canceled)) {
			t.Fatalf("got=(%v,%v) want=%v cancelAt=%d", gotObs, got, wantErr, cancelAt)
		}
	})
}

func stepResult(step int, sigs chan<- os.Signal, send bool, wantErr *error) (bool, error) {
	if step == 1 {
		return true, nil
	}

	if step == 2 {
		*wantErr = errTest

		return false, errTest
	}

	if send {
		sigs <- os.Interrupt
	}

	return false, nil
}
