// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const (
	checkLimit      = 2 * time.Minute
	agyRenewalLimit = 45 * time.Second
	// Codex 0.171.0 ends after 20 seconds if its first renewal request gets no answer.
	codexRenewalLimit = 5 * time.Minute
)

// refreshLimit is how long a renewal of a sign-in of this type can take, and zero for a
// type that the server doesn't renew.
func refreshLimit(kind secret.Type) time.Duration {
	if kind == secret.AgyLogin {
		return agyRenewalLimit
	}

	if kind == secret.CodexLogin {
		return codexRenewalLimit
	}

	return 0
}

// Clean has the provider clean a value that a person supplied. Every error is a
// *secret.Error.
func Clean(
	ctx context.Context, provider Provider, value port.SecretValue,
) (port.SecretResult, error) {
	return guarded(ctx, 0, func(context.Context) (port.SecretResult, error) {
		return provider.Clean(value)
	})
}

// Check gives the provider at most 2 minutes to validate the value. Every error
// is a *secret.Error.
func Check(
	ctx context.Context, provider Provider, home string, value port.SecretValue,
) (port.SecretAccount, error) {
	return guarded(ctx, checkLimit, func(ctx context.Context) (port.SecretAccount, error) {
		return provider.Check(ctx, home, value)
	})
}

// Refresh asks the provider to stop after limit and waits for its result.
// A replacement returned at the deadline must still be saved.
func Refresh(
	ctx context.Context, refresher Refresher, limit time.Duration, home string,
	value port.SecretValue,
) (port.SecretResult, error) {
	wait := context.WithoutCancel(ctx)

	return guarded(wait, 0, func(run context.Context) (port.SecretResult, error) {
		run, stop := context.WithTimeout(run, limit)
		defer stop()
		defer context.AfterFunc(ctx, stop)()

		return refresher.Refresh(run, home, value)
	})
}

// Prepare asks the provider for the path of the program for a person's sign-in, for at
// most 2 minutes. Every error is a *secret.Error.
func Prepare(ctx context.Context, preparer Preparer, home string) (string, error) {
	return guarded(ctx, checkLimit, func(ctx context.Context) (string, error) {
		return preparer.Prepare(ctx, home)
	})
}

// guarded drops the text of any error that isn't a *secret.Error, because it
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

	known, isKnown := errors.AsType[*secret.Error](err)
	failure := &secret.Error{Code: secret.Internal, Detail: ""}

	switch {
	case errors.Is(err, safego.ErrPanic):
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		failure.Code = secret.Timeout
	case ctx.Err() != nil:
		failure.Code = secret.Cancelled
	case isKnown:
		return none, known
	}

	return none, failure
}
