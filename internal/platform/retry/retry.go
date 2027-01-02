// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package retry

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"

	"go.tbhb.dev/afakt/internal/modules/faults"
)

// The waits between tries double from the first to the longest. All three numbers are guesses.
const (
	firstWait   = 250 * time.Millisecond
	longestWait = 5 * time.Second
	randomPart  = 0.25 // Each wait is up to this much shorter or longer.
)

// ErrNested means that Call or Retry ran inside another one, which would multiply the tries.
var ErrNested = errors.New("a call with its own tries ran inside another one")

// Options are the limits of a call, and what its reports say.
type Options struct {
	Operation string        // A fixed name, such as vmimage.resolve.
	Subject   string        // What has the fault, such as a registry's host.
	Limit     time.Duration // The time for all tries and waits. Zero passes at once.
	Tries     int           // How often Retry tries, at least once. Call ignores it.
	// FirstWait and LongestWait replace the usual first and longest wait. Zero keeps them.
	FirstWait, LongestWait time.Duration //exhaustruct:optional
	// Again has the failure modes that another try can fix. Retry returns every other error at once.
	Again []faults.FailureMode //exhaustruct:optional
	// Fault is what it means if Limit passes during a try. Zero names nothing.
	Fault faults.FailureMode //exhaustruct:optional
	// Reporter gets each change. Nil drops the reports.
	Reporter faults.Reporter //exhaustruct:optional
	// Telemetry records the call. Nil records nothing.
	Telemetry *Telemetry //exhaustruct:optional
}

type insideKey struct{}

// Call runs try once, within the limit, and reports a fault that it meets.
func Call(ctx context.Context, opts Options, try func(context.Context) error) error {
	opts.Tries = 1

	return Retry(ctx, opts, try)
}

// Retry runs try until it works, within the limits, and reports each change. A second try has to be harmless.
//
// Only an error that names a failure mode in opts.Again gets another try. Any other error comes back at once and
// unchanged. If that one names a failure mode, its report says unresolved. So a name alone never causes another try.
//
// If Limit passes during a try, an unnamed error that says so gets the failure mode in opts. A caller's earlier
// deadline counts as the limit. A fault has ended only if a later try works.
//
// If the caller cancels ctx, a failure comes back as context.Canceled, and isn't reported. A try that still works
// counts, because its effect is there. A cancel that comes once Retry reports the result is too late to change it.
//
// Try has to pass its context on to everything that it calls. Retry can't stop a try that ignores the context, and
// without it, it can't see that another Retry runs inside.
func Retry(ctx context.Context, opts Options, try func(context.Context) error) error {
	if ctx.Value(insideKey{}) != nil {
		return ErrNested
	}

	ctx, end := opts.Telemetry.start(ctx, opts)
	calls := &history{opts: opts}

	var err error

	result := failed // It stays that way if try panics.

	defer func() { end(calls.tries, result, err) }()

	result, err = retry(ctx, opts, calls, try)

	return err
}

// retry does the work of Retry, and also says how the call ended.
func retry(
	ctx context.Context, opts Options, calls *history, try func(context.Context) error,
) (outcome, error) {
	limited, cancel := context.WithTimeout(context.WithValue(ctx, insideKey{}, true), opts.Limit)
	defer cancel()

	var err error

	policy := retrypolicy.NewBuilder[any]().
		HandleIf(func(_ any, err error) bool {
			fault, named := faults.Of(err)

			return named && slices.Contains(opts.Again, fault)
		}).
		// Zero would mean no limit to the library.
		WithMaxAttempts(max(opts.Tries, 1)).
		WithBackoff(cmp.Or(opts.FirstWait, firstWait), cmp.Or(opts.LongestWait, longestWait)).
		WithJitterFactor(randomPart).
		ReturnLastFailure().
		OnRetryScheduled(func(failsafe.ExecutionScheduledEvent[any]) { calls.retry(ctx, err) }).
		Build()

	// The library returns the context's error if the limit passes in a wait, so err keeps the result of the last try.
	_ = failsafe.With(policy).WithContext(limited).Run(func() error {
		// The limit can pass right after a wait.
		if limited.Err() == nil {
			calls.tries++

			err = try(limited)
			if outOfTime(limited, err) {
				err = faults.Wrap(opts.Fault, opts.Subject, err)
			}
		}

		return err
	})

	// Nothing has failed yet, so there's no fault to name.
	if calls.tries == 0 {
		err = limited.Err()
	}

	result := calls.finish(ctx, err)
	if result == canceled {
		err = context.Canceled
	}

	return result, err
}

// outOfTime says whether err comes from the deadline of ctx. A connection with the same deadline can notice it before
// ctx does, and has an error of its own. ErrSilent isn't one, because it says nothing about the deadline.
func outOfTime(ctx context.Context, err error) bool {
	deadline, _ := ctx.Deadline()
	failed, ok := errors.AsType[interface {
		error
		Timeout() bool
	}](err)
	timeout := errors.Is(err, context.DeadlineExceeded) || ok && failed.Timeout()

	return timeout && !time.Now().Before(deadline)
}
