// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const budget = 10 * time.Second

// fakeStarts is a database with the pending stops of each worker. Its stops get
// numbers as the store's do.
type fakeStarts struct {
	workers.Starts

	mu      sync.Mutex
	control map[string]int64
	pending map[string][]worker.Stop
}

func newStarts() *fakeStarts {
	return &fakeStarts{
		Starts: nil, mu: sync.Mutex{}, control: map[string]int64{},
		pending: map[string][]worker.Stop{},
	}
}

func (f *fakeStarts) ReportAnswer(_ context.Context, report worker.Report) (worker.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return worker.Answer{
		Replaced: false, Control: f.control[report.ID], Stops: f.pending[report.ID],
	}, nil
}

// StopStart marks a start of the worker that projectID names.
func (f *fakeStarts) StopStart(
	_ context.Context, workerID, _, startID string, grace time.Duration,
) (worker.Notice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.control[workerID]++
	number := f.control[workerID]
	f.pending[workerID] = append(f.pending[workerID], worker.Stop{
		StartID: startID, Reservation: 1, Number: number, Reason: worker.RequestedStop,
		Grace: grace, Unknown: false,
	})

	return worker.Notice{WorkerID: workerID, Number: number}, nil
}

func stoppable() *workers.Service {
	service := workers.New(new(store))
	service.Starts = newStarts()

	return service
}

// sent is one report's wait, and when it began.
type sent struct {
	began    time.Time
	answered chan time.Duration
	report   worker.Report
}

// report sends a report that repeats control, and waits for its answer in the
// background. A negative control is none.
func report(
	t *testing.T, service *workers.Service, identifier string, sequence int, control int64,
) sent {
	t.Helper()

	var next worker.Report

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

func askStop(t *testing.T, service *workers.Service) {
	t.Helper()

	err := service.StopStart(t.Context(), "a", "workload", "start", time.Second)
	if err != nil {
		t.Fatal(err)
	}
}

// A new stop ends the wait of its worker's open report, and of no other.
func TestStopWakesItsWorker(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service := stoppable()
		mine, other := report(t, service, "a", 1, 0), report(t, service, "b", 1, 0)

		time.Sleep(time.Second)
		askStop(t, service)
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
		service := stoppable()
		askStop(t, service)

		for sequence := 1; sequence <= 3; sequence++ {
			open := report(t, service, "a", sequence, 0)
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
			service := stoppable()
			askStop(t, service)

			began, reports := time.Now(), 0

			// The bound ends a quick loop, in which no time passes.
			for time.Since(began) < time.Hour && reports <= int(time.Hour/budget) {
				reports++
				report(t, service, "a", reports, control).after(t, budget)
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
		service := stoppable()
		sequence := 0

		next := func(want time.Duration, during func()) {
			sequence++
			open := report(t, service, "a", sequence, -1)

			time.Sleep(time.Second)
			during()
			open.after(t, want)

			_, err := service.Answer(t.Context(), open.report)
			if err != nil {
				t.Fatal(err)
			}
		}
		stop, nothing := func() { askStop(t, service) }, func() {}

		for range 3 {
			next(time.Second, stop)
			next(budget, nothing)
			next(budget, nothing)
		}

		// This one comes after an answer and before the next report.
		askStop(t, service)
		next(0, nothing)
		next(budget, nothing)
	})
}

// A stop that was stored between the save and the wait still ends the wait.
func TestStopBeforeTheWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service := stoppable()
		control := int64(0)

		var next worker.Report

		next.ID, next.Run, next.Sequence, next.Control = "a", 1, 1, &control
		ctx, cancel := context.WithTimeout(t.Context(), budget)

		defer cancel()

		wait, err := service.Report(ctx, next)
		if err != nil {
			t.Fatal(err)
		}

		askStop(t, service)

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
		service := stoppable()
		first := report(t, service, "a", 1, 0)

		time.Sleep(time.Second)

		second := report(t, service, "a", 2, 0)

		first.after(t, time.Second)
		second.after(t, budget)
	})
}
