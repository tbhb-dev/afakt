// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"context"
	"errors"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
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
	// Fault is what it means if Limit passes during a try. Zero names nothing.
	Fault Fault //exhaustruct:optional
	// Reporter gets each change. Nil drops the reports.
	Reporter Reporter //exhaustruct:optional
}

type insideKey struct{}

// Call runs try once, within the limit, and reports a fault that it meets.
func Call(ctx context.Context, opts Options, try func(context.Context) error) error {
	opts.Tries = 1

	return Retry(ctx, opts, try)
}

// Retry runs try until it works, within the limits, and reports each change. A second try has to be harmless.
//
// Only an error that names a fault (see Of) gets another try. Any other error comes back at once and unchanged, so a
// full disk never gets the name of a fault. Once the limit has passed, an unnamed error gets the one in opts, and a
// fault that an earlier try met is unresolved: nobody saw it end. A caller's earlier deadline counts as the limit. If the caller cancels ctx, the result is context.Canceled, and nothing
// more is reported.
func Retry(ctx context.Context, opts Options, try func(context.Context) error) error {
	if ctx.Value(insideKey{}) != nil {
		return ErrNested
	}

	limited, cancel := context.WithTimeout(context.WithValue(ctx, insideKey{}, true), opts.Limit)
	defer cancel()

	// Nothing has failed yet, so there's no fault to name.
	err := limited.Err()
	if err != nil {
		return err //nolint:wrapcheck // The caller compares it with the context's errors.
	}

	calls := &history{opts: opts}

	policy := retrypolicy.NewBuilder[any]().
		HandleIf(func(_ any, err error) bool {
			_, named := Of(err)

			return named
		}).
		// Zero would mean no limit to the library.
		WithMaxAttempts(max(opts.Tries, 1)).
		WithBackoff(firstWait, longestWait).
		WithJitterFactor(randomPart).
		ReturnLastFailure().
		OnRetryScheduled(func(failsafe.ExecutionScheduledEvent[any]) { calls.note(ctx, Handling, err) }).
		Build()

	// The library returns the context's error if the limit passes in a wait, so err keeps the result of the last try.
	_ = failsafe.With(policy).WithContext(limited).Run(func() error {
		calls.tries++

		err = try(limited)
		if err != nil && limited.Err() != nil {
			calls.cut = true
			err = Wrap(opts.Fault, opts.Subject, err)
		}

		return err
	})

	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}

	calls.note(ctx, Unresolved, err)

	return err
}
