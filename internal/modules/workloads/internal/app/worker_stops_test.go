// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const budget = 10 * time.Second

// stoppable has the workers a and b, without a saved report.
func stoppable() (*app.ReportService, *memory) {
	store := newMemory()

	for _, id := range []string{"a", "b"} {
		store.addWorker(id, 1)
		row := store.rows[id]
		row.Sequence = 0
		store.rows[id] = row
	}

	return reportService(store), store
}

// sent is one report's wait, and when it began.
type sent struct {
	began    time.Time
	answered chan time.Duration
	report   workloads.Report
}

// send sends a report that repeats control, and waits for its answer in the
// background. A negative control is none.
func send(
	t *testing.T, service *app.ReportService, identifier string, sequence int, control int64,
) sent {
	t.Helper()

	var next workloads.Report

	next.ID, next.Run, next.Sequence = identifier, 1, sequence
	if control >= 0 {
		next.Control = &control
	}

	ctx, cancel := context.WithTimeout(t.Context(), budget)
	t.Cleanup(cancel)

	wait, err := service.Report(ctx, next)
	if err != nil {
		t.Fatal(err)
	}

	open := sent{began: time.Now(), answered: make(chan time.Duration, 1), report: next}

	go func() {
		wait()

		open.answered <- time.Since(open.began)
	}()

	return open
}

func (s sent) after(t *testing.T, want time.Duration) {
	t.Helper()

	if got := <-s.answered; got != want {
		t.Errorf("report %d answered after %s, want %s", s.report.Sequence, got, want)
	}
}

// askStop stops one more claimed instance of the worker a.
func askStop(t *testing.T, service *app.ReportService, store *memory) {
	t.Helper()

	number := len(store.instances)
	workload, instance := name("workload", number), name("instance", number)

	store.mu.Lock()
	store.reserve(workload, instance, "a")
	claimed := store.instances[instance]
	claimed.State, claimed.ClaimedAt = workloads.InstanceClaimed, time.Now()
	store.instances[instance] = claimed
	store.mu.Unlock()

	err := service.StopInstance(
		t.Context(),
		projectID,
		workload,
		instance,
		workloads.Terminate,
		time.Second,
	)
	if err != nil {
		t.Fatal(err)
	}
}

// A new stop ends the wait of its worker's open report, and of no other.
func TestStopWakesItsWorker(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service, store := stoppable()
		mine, other := send(t, service, "a", 1, 0), send(t, service, "b", 1, 0)

		time.Sleep(time.Second)
		askStop(t, service, store)
		mine.after(t, time.Second)
		other.after(t, budget)

		answer, err := service.Answer(t.Context(), mine.report)
		if err != nil || len(answer.Stops) != 1 || answer.Control != 1 {
			t.Errorf("got %+v, %v", answer, err)
		}

		theirs, err := service.Answer(t.Context(), other.report)
		if err != nil || theirs.Stops != nil {
			t.Errorf("the other worker got %+v, %v", theirs, err)
		}
	})
}

// Each report of a worker that lost the answer gets the stop at once.
func TestLostAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service, store := stoppable()
		askStop(t, service, store)

		for sequence := 1; sequence <= 3; sequence++ {
			open := send(t, service, "a", sequence, 0)
			open.after(t, 0)

			answer, err := service.Answer(t.Context(), open.report)
			if err != nil || len(answer.Stops) != 1 {
				t.Errorf("report %d got %+v, %v", sequence, answer, err)
			}
		}
	})
}

// A stop that the worker has stored leaves the ordinary pace: one report each
// ten seconds, however long the stop stays pending.
func TestKnownStopKeepsThePace(t *testing.T) {
	t.Parallel()

	for _, control := range []int64{1, 2} {
		synctest.Test(t, func(t *testing.T) {
			service, store := stoppable()
			askStop(t, service, store)

			began, reports := time.Now(), 0

			// The bound ends a quick loop, in which no time passes.
			for time.Since(began) < time.Hour && reports <= int(time.Hour/budget) {
				reports++
				send(t, service, "a", reports, control).after(t, budget)
			}

			if reports != int(time.Hour/budget) {
				t.Errorf("control %d: %d reports in an hour", control, reports)
			}
		})
	}
}

// Each new stop ends the wait of a report without a control number once. While
// the stop is pending, the reports after that keep the ordinary pace.
func TestStopWakesOnceWithoutControl(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service, store := stoppable()
		sequence := 0

		next := func(want time.Duration, during func()) {
			sequence++
			open := send(t, service, "a", sequence, -1)

			time.Sleep(time.Second)
			during()
			open.after(t, want)

			_, err := service.Answer(t.Context(), open.report)
			if err != nil {
				t.Fatal(err)
			}
		}
		stop, nothing := func() { askStop(t, service, store) }, func() {}

		for range 3 {
			next(time.Second, stop)
			next(budget, nothing)
			next(budget, nothing)
		}

		// This one comes after an answer and before the next report.
		askStop(t, service, store)
		next(0, nothing)
		next(budget, nothing)
	})
}

// A stop that was stored between the save and the wait still ends the wait.
func TestStopBeforeTheWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service, store := stoppable()
		control := int64(0)

		var next workloads.Report

		next.ID, next.Run, next.Sequence, next.Control = "a", 1, 1, &control
		ctx, cancel := context.WithTimeout(t.Context(), budget)

		defer cancel()

		wait, err := service.Report(ctx, next)
		if err != nil {
			t.Fatal(err)
		}

		askStop(t, service, store)

		began := time.Now()

		wait()

		if waited := time.Since(began); waited != 0 {
			t.Errorf("waited %s", waited)
		}
	})
}

// A newer report ends the wait of the one that it replaces.
func TestNewerReportReplaces(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service, _ := stoppable()
		first := send(t, service, "a", 1, 0)

		time.Sleep(time.Second)

		second := send(t, service, "a", 2, 0)

		first.after(t, time.Second)
		second.after(t, budget)
	})
}
