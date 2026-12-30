// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// standIn is a Local made of functions.
type standIn struct {
	enter  func(context.Context) (Guest, error)
	exited func() (int, bool, error)
}

//nolint:ireturn // A stand-in returns whatever guest the test wants.
func (s standIn) Enter(ctx context.Context, _ string, _ time.Duration) (Guest, error) {
	return s.enter(ctx)
}

func (s standIn) Exited(context.Context, string) (int, bool, error) { return s.exited() }

// entering is a Local that nobody asks about the end of its main process.
func entering(enter func(context.Context) (Guest, error)) standIn {
	return standIn{
		enter:  enter,
		exited: func() (int, bool, error) { return 0, false, workloads.ErrUnsupported },
	}
}

// exiting is a Local that nobody enters.
func exiting(exited func() (int, bool, error)) standIn {
	return standIn{
		enter:  func(context.Context) (Guest, error) { return nil, workloads.ErrUnsupported },
		exited: exited,
	}
}

func TestWhyKilled(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		delay := time.Duration(rapid.Int64Range(0, int64(time.Second)).Draw(run, "delay"))
		mainStatus := rapid.IntRange(0, 255).Draw(run, "main status")

		var (
			err     error
			elapsed time.Duration
		)

		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			err = whyKilled(t.Context(), exiting(func() (int, bool, error) {
				return mainStatus, time.Since(start) >= delay, nil
			}), faultNames{}, "", errMemory)
			elapsed = time.Since(start)
		})

		want := fmt.Sprintf("main-process-ends-first: the workload's main process ended "+
			"with status %d, and that ends every command in the workload", mainStatus)

		if !errors.Is(err, errMainEnded) || err.Error() != want {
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
			exited := exiting(func() (int, bool, error) { return 0, false, readErr })

			want := time.Second
			if readErr != nil {
				want = 0
			}

			err := whyKilled(t.Context(), exited, faultNames{}, "", errMemory)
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
