// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health_test

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/health"
)

func readiness(service context.Context, t *testing.T, list *health.Checklist) health.Readiness {
	t.Helper()

	ready, err := list.Readiness(service)
	if err != nil {
		t.Fatal(err)
	}

	return ready
}

// Safety: a program is ready only while every check of readiness passes and it doesn't
// stop. A check of liveness doesn't count, as for /readyz.
func TestReadinessIsReadyz(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		results := rapid.SliceOfN(rapid.Bool(), 0, 4).Draw(trial, "results")
		stops := rapid.Bool().Draw(trial, "stops")

		list := new(health.Checklist)
		list.Live("never", func(context.Context) bool { return false })

		want := !stops

		for i, result := range results {
			list.Ready(strconv.Itoa(i), func(context.Context) bool { return result })

			want = want && result
		}

		service, stop := context.WithCancel(context.Background())
		defer stop()

		if stops {
			stop()
		}

		ready, err := list.Readiness(service)
		if err != nil {
			trial.Fatal(err)
		}

		got, err := ready(context.Background())
		if err != nil || got != want {
			trial.Fatalf("ready = %v, %v, want %v", got, err, want)
		}
	})
}

// Safety: an answer from before the program stopped doesn't keep it ready. Callers of one
// second share one run of the checks.
func TestReadinessReusesRunUntilStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32

		list := new(health.Checklist)
		list.Ready("database", func(context.Context) bool {
			runs.Add(1)

			return true
		})

		service, stop := context.WithCancel(t.Context())
		defer stop()

		ready := readiness(service, t, list)

		for range 100 {
			got, err := ready(t.Context())
			if err != nil || !got {
				t.Fatalf("ready = %v, %v", got, err)
			}
		}

		if runs.Load() != 1 {
			t.Fatalf("the check ran %d times", runs.Load())
		}

		stop()

		got, err := ready(t.Context())
		if err != nil || got {
			t.Fatalf("ready = %v, %v after the stop", got, err)
		}
	})
}

// Liveness: a caller gets an answer by when its context ends, also while a check hangs.
func TestReadinessEndsWithItsCaller(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		list := new(health.Checklist)
		list.Ready("database", func(context.Context) bool {
			<-release

			return true
		})

		ready := readiness(t.Context(), t, list)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		start := time.Now()

		got, err := ready(ctx)
		if got || !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Second {
			t.Fatalf("ready = %v, %v after %v", got, err, time.Since(start))
		}

		close(release)
		synctest.Wait()
		time.Sleep(3 * time.Second) // The run's own limit ends its context.
	})
}

func TestReadinessRefusesOneNameTwice(t *testing.T) {
	t.Parallel()

	list := new(health.Checklist)
	list.Ready("database", func(context.Context) bool { return true })
	list.Live("database", func(context.Context) bool { return true })

	ready, err := list.Readiness(t.Context())
	if err == nil || ready != nil {
		t.Fatalf("Readiness took two checks of one name: %v", err)
	}
}

// asksBoth asks /readyz and the Readiness of list, in this order or the other one. Both have
// to say that the program is ready.
func asksBoth(t *testing.T, list *health.Checklist, readyzFirst bool) {
	t.Helper()

	probes := handler(t.Context(), t, list)
	ready := readiness(t.Context(), t, list)

	readyz := func() {
		if code, body := probe(t, probes, "/readyz"); code != http.StatusOK {
			t.Errorf("/readyz first %t: %d %s", readyzFirst, code, body)
		}
	}
	other := func() {
		got, err := ready(t.Context())
		if err != nil || !got {
			t.Errorf("/readyz first %t: ready = %v, %v", readyzFirst, got, err)
		}
	}

	if readyzFirst {
		readyz()
		other()

		return
	}

	other()
	readyz()
}

// Safety: /readyz and Readiness answer from one result, whichever is asked first. Within a
// second they share one run of the checks, also when a check would by then say otherwise.
func TestReadinessSharesResultWithReadyz(t *testing.T) {
	t.Parallel()

	for _, readyzFirst := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			var runs atomic.Int32

			list := new(health.Checklist)
			// It passes only in its first run.
			list.Ready("database", func(context.Context) bool { return runs.Add(1) == 1 })

			asksBoth(t, list, readyzFirst)

			if runs.Load() != 1 {
				t.Errorf("/readyz first %t: the check ran %d times", readyzFirst, runs.Load())
			}
		})
	}
}
