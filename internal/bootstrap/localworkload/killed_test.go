// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Exercise the private exit record polling.

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/support/faults"
)

func TestWhyKilled(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		delay := time.Duration(rapid.Int64Range(0, int64(time.Second)).Draw(run, "delay"))
		mainStatus := rapid.IntRange(0, 255).Draw(run, "main status")

		var (
			err     error
			elapsed time.Duration
		)

		synctest.Test(t, func(_ *testing.T) {
			start := time.Now()
			err = whyKilled(137, func() (int, bool, error) {
				return mainStatus, time.Since(start) >= delay, nil
			}, errMemory)
			elapsed = time.Since(start)
		})

		fault, _ := faults.Of(err)
		want := fmt.Sprintf("main-process-ends-first: the workload's main process ended "+
			"with status %d, and that ends every command in the workload", mainStatus)

		if fault != faults.MainProcessEndsFirst || err.Error() != want {
			run.Fatalf("exit record after %s: %v", delay, err)
		}

		if elapsed < delay || elapsed > min(delay+20*time.Millisecond, time.Second) {
			run.Fatalf("exit record after %s, returned after %s", delay, elapsed)
		}
	})
}

func TestWhyKilledFallback(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, readErr := range []error{nil, os.ErrPermission} {
			start := time.Now()
			exited := func() (int, bool, error) { return 0, false, readErr }

			err := whyKilled(7, exited, errMemory)
			if err != nil || time.Since(start) != 0 {
				t.Fatalf("status 7: %v after %s", err, time.Since(start))
			}

			want := time.Second
			if readErr != nil {
				want = 0
			}

			err = whyKilled(137, exited, errMemory)
			if !errors.Is(err, errMemory) || time.Since(start) != want {
				t.Fatalf(
					"record error %v: %v after %s, want %s",
					readErr,
					err,
					time.Since(start),
					want,
				)
			}
		}
	})
}
