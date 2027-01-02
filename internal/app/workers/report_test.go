// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

type store struct {
	delay time.Duration
	err   error
}

func (s store) SaveWorkerReport(context.Context, worker.Report) error {
	<-time.After(s.delay)

	return s.err
}

func TestReportBudget(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const budget = 10 * time.Second

		for _, test := range []store{
			{0, nil},
			{4 * time.Second, nil},
			{11 * time.Second, nil},
			{0, worker.ErrNameInUse},
			{0, io.ErrClosedPipe},
		} {
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), budget)

			var report worker.Report

			report.Run, report.Sequence = 1, 1
			service := workers.New(test)
			wait, err := service.Report(ctx, report)
			want := test.delay

			if err == nil {
				wait()

				want = max(want, budget)
			}

			cancel()

			if !errors.Is(err, test.err) || time.Since(start) != want ||
				(wait == nil) != (err != nil) {
				t.Fatalf("%v: after %s got %v, want %s", test, time.Since(start), err, want)
			}
		}
	})
}

// Each save gets a number starting at zero. Wait and cancel name that number.
// The last digit of a pair is the sequence, the rest is the run.
const (
	begin = "wait"
	stop  = "cancel"
)

type event struct {
	action string // A worker ID for a save, or begin or stop.
	number int
}

func TestReportOrder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// Save A before B but wait on B first. Its equal and another ID follow.
		events := make([]event, 0, 19)
		events = append(events, event{"a", 19}, event{"a", 21}, event{begin, 1}, event{begin, 0})
		events = append(events, event{"a", 21}, event{begin, 2}, event{"b", 31}, event{begin, 3})
		// Cancel the replaced report, then replace its successor too.
		events = append(events, event{"a", 22}, event{begin, 4}, event{stop, 1})
		events = append(events, event{"a", 23}, event{begin, 5}, event{stop, 5})
		events = append(events, event{"a", 23}, event{begin, 6})
		events = append(events, event{"b", 32}, event{stop, 7}, event{begin, 7})

		step := play(t, events)
		if step >= 0 {
			t.Fatalf("wrong wait after event %d", step)
		}
	})
}

func TestReportHistory(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		events := rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) event {
			action := rapid.SampledFrom([]string{"a", "b", "c", begin, begin, begin, stop}).
				Draw(draw, "action")
			if action == begin || action == stop {
				return event{action, rapid.IntRange(0, 40).Draw(draw, "index")}
			}

			return event{action, 10*rapid.IntRange(1, 3).Draw(draw, "run") +
				rapid.IntRange(1, 4).Draw(draw, "sequence")}
		}), 5, 40).Draw(trial, "events")

		var step int

		synctest.Test(t, func(t *testing.T) { step = play(t, events) })

		if step >= 0 {
			trial.Fatalf("wrong wait after event %d", step)
		}
	})
}

type request struct {
	event

	cancel context.CancelFunc
	err    func() error
	wait   func() bool
	done   chan struct{}
}

func save(t *testing.T, service *workers.Service, input event) *request {
	t.Helper()

	var report worker.Report

	report.ID, report.Run, report.Sequence = input.action, input.number/10, input.number%10
	ctx, cancel := context.WithCancel(t.Context())

	wait, err := service.Report(ctx, report)
	if err != nil {
		cancel()
		t.Fatal(err)
	}

	return &request{input, cancel, ctx.Err, wait, nil}
}

func (r *request) apply(action string, latest map[string]*request) {
	if action == stop {
		r.cancel()

		return
	}

	if r.done != nil {
		return
	}

	r.done = make(chan struct{}, 1)
	go func() { r.wait(); r.done <- struct{}{} }()

	if last := latest[r.action]; last == nil || r.number > last.number {
		latest[r.action] = r
	}
}

func play(t *testing.T, events []event) int {
	t.Helper()

	all := make([]*request, 0, len(events))

	service := workers.New(new(store))
	latest := map[string]*request{}

	for step, input := range events {
		switch input.action {
		case begin, stop:
			if len(all) == 0 {
				continue
			}

			all[input.number%len(all)].apply(input.action, latest)
		default:
			req := save(t, service, input)
			defer req.cancel()

			all = append(all, req)
		}

		synctest.Wait()

		for _, req := range all {
			waiting := req.done != nil && len(req.done) == 0
			if waiting != (req == latest[req.action] && req.err() == nil) {
				return step
			}
		}
	}

	return -1
}
