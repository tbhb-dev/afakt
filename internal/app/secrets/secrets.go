// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const (
	createLimit = 15 * time.Minute
	checkLimit  = 2 * time.Minute
	// A provider can report a saved replacement after this deadline.
	refreshLimit = 45 * time.Second
)

// Create asks the provider for a new value. A limit of zero means 15 minutes.
// Every error is a *port.SecretError.
func Create(
	ctx context.Context, provider port.SecretProvider, limit time.Duration,
	home string, person port.SecretPerson, options port.SecretOptions,
) (port.SecretResult, error) {
	if limit == 0 {
		limit = createLimit
	}

	return guarded(ctx, limit, func(ctx context.Context) (port.SecretResult, error) {
		return provider.Create(ctx, home, person, options)
	})
}

// Check gives the provider at most 2 minutes to validate the value. Every error
// is a *port.SecretError.
func Check(
	ctx context.Context, provider port.SecretProvider, home string, value port.SecretValue,
) (port.SecretAccount, error) {
	return guarded(ctx, checkLimit, func(ctx context.Context) (port.SecretAccount, error) {
		return provider.Check(ctx, home, value)
	})
}

// Refresh asks the provider to stop after 45 seconds and waits for its result.
// A replacement returned at the deadline must still be saved.
func Refresh(
	ctx context.Context, refresher port.SecretRefresher, home string, value port.SecretValue,
) (port.SecretResult, error) {
	wait := context.WithoutCancel(ctx)

	return guarded(wait, 0, func(run context.Context) (port.SecretResult, error) {
		run, stop := context.WithTimeout(run, refreshLimit)
		defer stop()
		defer context.AfterFunc(ctx, stop)()

		return refresher.Refresh(run, home, value)
	})
}

// Prepare asks the provider for the path of the program for a person's sign-in, for at
// most 2 minutes. Every error is a *port.SecretError.
func Prepare(ctx context.Context, preparer port.SecretPreparer, home string) (string, error) {
	return guarded(ctx, checkLimit, func(ctx context.Context) (string, error) {
		return preparer.Prepare(ctx, home)
	})
}

// guarded drops the text of any error that isn't a *port.SecretError, because it
// can quote a value or a vendor.
//
//nolint:ireturn // The result has the type that the caller chose.
func guarded[T any](
	ctx context.Context, limit time.Duration, task func(context.Context) (T, error),
) (T, error) {
	if limit > 0 {
		var stop context.CancelFunc

		ctx, stop = context.WithTimeout(ctx, limit)
		defer stop()
	}

	result, err := safego.Run(ctx, task)
	if err == nil {
		return result, nil
	}

	var none T

	known, isKnown := errors.AsType[*port.SecretError](err)
	failure := &port.SecretError{Code: port.SecretInternal, Detail: "", Granted: false}

	switch {
	case errors.Is(err, safego.ErrPanic):
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		failure.Code = port.SecretTimeout
	case ctx.Err() != nil:
		failure.Code = port.SecretCancelled
	case isKnown:
		return none, known
	}

	return none, failure
}
