// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package retry_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/platform/retry:retry_test --test_arg=-rapid.seed=SEED
//
// The waits between tries are random, and a seed doesn't fix them. So tries take whole minutes, and limits and cancels
// come a little after a whole minute, where no wait can end. Then the length of a wait never changes a result.
const (
	mostTries = 6                // The waits between so many tries take less than 10 seconds.
	hour      = 60 * time.Minute // Longer than any limit here.
	never     = -1
)

var errElsewhere = faults.Wrap(imageRegistryUnreachable(), "docker.io", errRefused)

// step is what one try does.
type step struct {
	result error
	takes  time.Duration
	deaf   bool // It ignores its context.
}

// plan is a call of Retry, and what happens during it.
type plan struct {
	allowed  int
	again    []faults.FailureMode
	limit    time.Duration
	deadline bool // The limit is the caller's deadline.
	cancel   time.Duration
	steps    []step // The last one repeats.

	telemetry *retry.Telemetry //exhaustruct:optional
}

// GoString is how rapid prints a plan of a failed case.
func (p plan) GoString() string {
	var text strings.Builder

	fmt.Fprintf(&text, "%d tries in %s, again after %v", p.allowed, p.limit, p.again)

	if p.deadline {
		text.WriteString(" of the caller")
	}

	if p.cancel != never {
		fmt.Fprintf(&text, ", canceled after %s", p.cancel)
	}

	for _, next := range p.steps {
		fmt.Fprintf(&text, "; %v after %s", next.result, next.takes)

		if next.deaf {
			text.WriteString(" whatever its context says")
		}
	}

	return text.String()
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

// steps draws what a try does. Most of the results name a failure mode, because only those can get another try.
func steps(deaf *rapid.Generator[bool]) *rapid.Generator[step] {
	return rapid.Custom(func(run *rapid.T) step {
		return step{
			result: rapid.SampledFrom([]error{
				nil,
				errDiskFull,
				os.ErrDeadlineExceeded,
				errUnreachable,
				errSlow,
				errElsewhere,
				errFull,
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
			allowed: rapid.OneOf(rapid.IntRange(2, mostTries), rapid.IntRange(-1, 1)).
				Draw(run, "allowed"),
			again: rapid.SliceOfDistinct(
				rapid.SampledFrom(
					[]faults.FailureMode{imageRegistryUnreachable(), imageDownloadSlow()},
				),
				rapid.ID,
			).Draw(run, "again"),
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
	over   bool  // Its context was over when it began.
	result error //exhaustruct:optional
}

// outcome is what a call did.
type outcome struct {
	tries    []try           //exhaustruct:optional
	reports  []faults.Report //exhaustruct:optional
	err      error           //exhaustruct:optional
	took     time.Duration   //exhaustruct:optional
	canceled bool            //exhaustruct:optional // The caller canceled before the call returned.
}

func (o *outcome) Report(_ context.Context, report faults.Report) {
	o.reports = append(o.reports, report)
}

// worked says whether there was a try, and the last one worked.
func (o *outcome) worked() bool {
	return len(o.tries) > 0 && o.tries[len(o.tries)-1].result == nil
}

// about is what a report is about.
type about struct {
	fault   faults.FailureMode
	subject string
}

// met returns the faults that the tries met, and the one that the call named itself because the limit passed in a try.
func (o *outcome) met() []about {
	results := append(make([]error, 0, 1+len(o.tries)), o.err)
	for _, now := range o.tries {
		results = append(results, now.result)
	}

	var all []about

	for _, err := range results {
		fault, named := faults.Of(err)

		switch {
		case errors.Is(err, errElsewhere):
			all = append(all, about{fault, "docker.io"})
		case named:
			all = append(all, about{fault, registry})
		}
	}

	return all
}

// play makes the call in a bubble with its own clock, and logs what it did for a failed case.
func play(t *testing.T, run *rapid.T, called plan) *outcome {
	t.Helper()

	done := &outcome{}

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		opts, start := options(done, called.allowed, called.limit), time.Now()
		opts.Again, opts.Telemetry = called.again, called.telemetry

		if called.deadline {
			opts.Limit = hour

			var stop context.CancelFunc

			ctx, stop = context.WithTimeout(ctx, called.limit)
			defer stop()
		}

		if called.cancel == 0 {
			cancel()
		} else if called.cancel != never {
			defer time.AfterFunc(called.cancel, cancel).Stop()
		}

		done.err = retry.Retry(ctx, opts, func(ctx context.Context) error {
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

		for _, report := range done.reports {
			if report.State == faults.Ended && !done.worked() {
				run.Fatalf("a fault ended, and the last try didn't work")
			}
		}
	})
}

// By the time that the call returns, each fault that a try met has one last report, unless the caller canceled and the
// last try failed.
func TestEveryFaultGetsOneLastReport(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		done := play(t, run, plans(rapid.Bool()).Draw(run, "call"))
		over := map[about]bool{}

		for _, report := range done.reports {
			fault := about{report.Fault, report.Subject}
			if over[fault] {
				run.Fatalf("a fault got a report after its last one")
			}

			over[fault] = report.State != faults.Handling
		}

		quiet := done.canceled && !done.worked()

		for _, fault := range done.met() {
			if over[fault] == quiet {
				run.Fatalf("a fault got no last report, or got one after a cancel")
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

// Another try follows a failure mode in the caller's list, while there's time and a try left, and nothing else.
func TestOnlyListedFaultsGetAnotherTry(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		called := plans(rapid.Bool()).Draw(run, "call")
		done := play(t, run, called)

		for number, now := range done.tries {
			fault, named := faults.Of(now.result)
			listed := named && slices.Contains(called.again, fault)
			last := number == len(done.tries)-1
			stopped := done.canceled || done.took >= called.limit ||
				len(done.tries) >= called.allowed

			if !last && !listed {
				run.Fatalf("a try followed %v", now.result)
			}

			if last && listed && !stopped {
				run.Fatalf("no try followed %v", now.result)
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
