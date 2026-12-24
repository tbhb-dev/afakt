// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/support/faults:faults_test --test_arg=-rapid.seed=SEED
//
// The waits between tries are random, and a seed doesn't fix them. So tries take whole minutes, and limits and cancels
// come a little after a whole minute, where no wait can end. Then the length of a wait never changes a result.
const (
	mostTries = 6                // The waits between so many tries take less than 10 seconds.
	hour      = 60 * time.Minute // Longer than any limit here.
	never     = -1
)

var errElsewhere = faults.Wrap(faults.ImageRegistryUnreachable, "docker.io", errRefused)

// step is what one try does.
type step struct {
	result error
	takes  time.Duration
	deaf   bool // It ignores its context.
}

// plan is a call of Retry, and what happens during it.
type plan struct {
	allowed  int
	limit    time.Duration
	deadline bool // The limit is the caller's deadline.
	cancel   time.Duration
	steps    []step // The last one repeats.
}

// GoString is how rapid prints a plan of a failed case.
func (p plan) GoString() string {
	text := fmt.Sprintf("%d tries in %s", p.allowed, p.limit)
	if p.deadline {
		text += " of the caller"
	}

	if p.cancel != never {
		text += fmt.Sprintf(", canceled after %s", p.cancel)
	}

	for _, next := range p.steps {
		text += fmt.Sprintf("; %v after %s", next.result, next.takes)
		if next.deaf {
			text += " whatever its context says"
		}
	}

	return text
}

// moments draws a time of up to 3 minutes and one of rests, or zero. A rest is shorter than the first wait, or longer
// than all waits together.
func moments(rests ...time.Duration) *rapid.Generator[time.Duration] {
	later := rapid.Custom(func(run *rapid.T) time.Duration {
		minutes := rapid.IntRange(0, 3).Draw(run, "minutes")

		return time.Duration(minutes)*time.Minute + rapid.SampledFrom(rests).Draw(run, "rest")
	})

	return rapid.OneOf(later, later, later, rapid.Just(time.Duration(0)))
}

// steps draws what a try does. Half of the results name a fault, because only those get another try.
func steps(deaf *rapid.Generator[bool]) *rapid.Generator[step] {
	return rapid.Custom(func(run *rapid.T) step {
		return step{
			result: rapid.SampledFrom([]error{
				nil, errDiskFull, os.ErrDeadlineExceeded, errUnreachable, errSlow, errElsewhere,
			}).Draw(run, "result"),
			takes: time.Duration(rapid.IntRange(0, 2).Draw(run, "takes")) * time.Minute,
			deaf:  deaf.Draw(run, "deaf"),
		}
	})
}

// plans draws a call. The generator says whether a try can ignore its context.
func plans(deaf *rapid.Generator[bool]) *rapid.Generator[plan] {
	return rapid.Custom(func(run *rapid.T) plan {
		return plan{
			allowed:  rapid.OneOf(rapid.IntRange(2, mostTries), rapid.IntRange(-1, 1)).Draw(run, "allowed"),
			limit:    moments(30*time.Second, 100*time.Millisecond).Draw(run, "limit"),
			deadline: rapid.Bool().Draw(run, "deadline"),
			// It never comes together with the limit, unless both are there from the start.
			cancel: rapid.OneOf(
				rapid.Just(time.Duration(never)),
				moments(20*time.Second, 50*time.Millisecond),
			).Draw(run, "cancel"),
			steps: rapid.SliceOfN(steps(deaf), 1, mostTries).Draw(run, "steps"),
		}
	})
}

// try is what one try did.
type try struct {
	began  time.Duration
	over   bool // Its context was over when it began.
	result error
}

// outcome is what a call did.
type outcome struct {
	tries    []try
	reports  []faults.Report
	err      error
	took     time.Duration
	canceled bool // The caller canceled before the call returned.
}

func (o *outcome) Report(_ context.Context, report faults.Report) { o.reports = append(o.reports, report) }

// last returns the result of the last try, and whether there was one.
func (o *outcome) last() (error, bool) {
	if len(o.tries) == 0 {
		return nil, false
	}

	return o.tries[len(o.tries)-1].result, true
}

// play makes the call in a bubble with its own clock, and logs what it did for a failed case.
func play(t *testing.T, run *rapid.T, called plan) *outcome {
	t.Helper()

	done := &outcome{}

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		opts, start := options(done, called.allowed, called.limit), time.Now()

		if called.deadline {
			opts.Limit = hour

			var stop context.CancelFunc

			ctx, stop = context.WithTimeout(ctx, called.limit)
			defer stop()
		}

		switch called.cancel {
		case never:
		case 0:
			cancel()
		default:
			defer time.AfterFunc(called.cancel, cancel).Stop()
		}

		done.err = faults.Retry(ctx, opts, func(ctx context.Context) error {
			now := try{began: time.Since(start), over: ctx.Err() != nil}
			now.result = called.steps[min(len(done.tries), len(called.steps)-1)].run(ctx)
			done.tries = append(done.tries, now)

			return now.result
		})
		done.took, done.canceled = time.Since(start), errors.Is(ctx.Err(), context.Canceled)
	})

	for _, now := range done.tries {
		run.Logf("a try after %s returned %v", now.began, now.result)
	}

	for _, report := range done.reports {
		run.Logf("reported %s of %s as %s", report.Fault, report.Subject, report.State)
	}

	run.Logf("returned %v after %s", done.err, done.took)

	return done
}

func (s step) run(ctx context.Context) error {
	if s.deaf {
		time.Sleep(s.takes)

		return s.result
	}

	select {
	case <-ctx.Done():
	case <-time.After(s.takes):
	}

	// If both were there from the start, select takes any of them.
	if ctx.Err() != nil {
		return fmt.Errorf("wait: %w", ctx.Err())
	}

	return s.result
}

// A fault is reported as ended only if the last try worked.
func TestEndsOnlyAfterSuccess(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		done := play(t, run, plans(rapid.Bool()).Draw(run, "call"))
		result, tried := done.last()

		for _, report := range done.reports {
			if report.State == faults.Ended && (!tried || result != nil) {
				run.Fatalf("a fault ended, and the last try didn't work")
			}
		}
	})
}

// By the time that the call returns, each fault that a try met has one last report, unless the caller canceled and the
// last try failed.
func TestEveryFaultGetsOneLastReport(t *testing.T) {
	t.Parallel()

	type key struct {
		fault   faults.Fault
		subject string
	}

	rapid.Check(t, func(run *rapid.T) {
		done := play(t, run, plans(rapid.Bool()).Draw(run, "call"))
		result, _ := done.last()
		over := map[key]int{}

		for _, report := range done.reports {
			about := key{report.Fault, report.Subject}
			if over[about] > 0 {
				run.Fatalf("a fault got a report after its last one")
			}

			if report.State != faults.Handling {
				over[about]++
			}
		}

		want := 1
		if done.canceled && result != nil {
			want = 0
		}

		// The call names a fault of its own if the limit passes in a try.
		met := []error{done.err}
		for _, now := range done.tries {
			met = append(met, now.result)
		}

		for _, err := range met {
			fault, named := faults.Of(err)
			if !named {
				continue
			}

			subject := registry
			if errors.Is(err, errElsewhere) {
				subject = "docker.io"
			}

			if over[key{fault, subject}] != want {
				run.Fatalf("a fault got the wrong number of last reports")
			}
		}
	})
}

// No try begins after the limit or a cancel, and there are never more tries than allowed.
func TestTriesStayWithinLimits(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		called := plans(rapid.Bool()).Draw(run, "call")
		done := play(t, run, called)

		if len(done.tries) > max(called.allowed, 1) {
			run.Fatalf("there were more tries than allowed")
		}

		for _, now := range done.tries {
			if now.over || now.began >= called.limit {
				run.Fatalf("a try began after the limit or the cancel")
			}
		}
	})
}

// If each try obeys its context, the call returns by the limit, and at once after a cancel.
func TestReturnsInTime(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		called := plans(rapid.Just(false)).Draw(run, "call")
		done := play(t, run, called)

		if done.took > called.limit || called.cancel != never && done.took > called.cancel {
			run.Fatalf("the call returned too late")
		}
	})
}
