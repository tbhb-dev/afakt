// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Exercise the private lifecycle.

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errFake = errors.New("fake failure")

// fakeAttached ends its start and its main process after a time, unless ctx ends first.
type fakeAttached struct {
	starts, runs                            time.Duration
	followErr, waitErr, removeErr, closeErr error

	followed context.Context //nolint:containedctx // Wait has none.
	calls    []string
}

func (f *fakeAttached) Follow(
	ctx context.Context, _ *workload.TerminalSize, _, _ io.Writer,
) error {
	f.followed, f.calls = ctx, append(f.calls, "follow")

	select {
	case <-ctx.Done():
		return errors.Join(ctx.Err())
	case <-time.After(f.starts):
		return f.followErr
	}
}

func (f *fakeAttached) Wait() (workload.Exit, error) {
	select {
	case <-f.followed.Done():
		return workload.Exit{Code: 0}, errors.Join(f.followed.Err())
	case <-time.After(f.runs):
		return workload.Exit{Code: 7}, f.waitErr
	}
}

func (f *fakeAttached) Remove(ctx context.Context) error {
	deadline, limited := ctx.Deadline()
	if ctx.Err() == nil && limited && time.Until(deadline) <= removeLimit {
		f.calls = append(f.calls, "remove")
	}

	return f.removeErr
}

func (f *fakeAttached) Close() error {
	f.calls = append(f.calls, "close")

	return f.closeErr
}

// Safety: whatever fails or is canceled, and when, the workload is removed once
// with a live, limited context, and then the pipe is closed.
func TestAttachedCleanup(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		fail := func(name string) error {
			return rapid.SampledFrom([]error{nil, errFake}).Draw(check, name)
		}
		delay := func(name string) time.Duration {
			return time.Duration(rapid.IntRange(0, 3).Draw(check, name)) * time.Second
		}
		attached := &fakeAttached{ //nolint:exhaustruct_v5 // The calls fill the rest.
			followErr: fail("follow"), waitErr: fail("wait"),
			removeErr: fail("remove"), closeErr: fail("close"),
			starts: delay("starts"), runs: delay("runs"),
		}
		// Between the whole seconds of the fake, so that no two events meet.
		cancelAt := delay("cancel") + time.Second/2

		var (
			code int
			err  error
		)

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), cancelAt)
			defer cancel()

			code, err = attend(ctx, attached, io.Discard, io.Discard)
		})

		ran := attached.followErr == nil && attached.waitErr == nil &&
			attached.starts+attached.runs < cancelAt
		clean := attached.removeErr == nil && attached.closeErr == nil

		if !slices.Equal(attached.calls, []string{"follow", "remove", "close"}) ||
			(code == 7) != ran || (code == unknownStatus) == ran || (err == nil) != (ran && clean) {
			check.Fatalf("%q: %d, %v; ran %t, clean %t", attached.calls, code, err, ran, clean)
		}
	})
}

// Liveness: the end of ctx reaches a silent or slowly starting main process at
// once, and the caller returns after the removal.
func TestAttachedCancellation(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // A zero field doesn't delay or fail.
	for _, attached := range []*fakeAttached{{starts: time.Hour}, {runs: time.Hour}} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			began := time.Now()

			time.AfterFunc(time.Minute, cancel)

			code, err := attend(ctx, attached, io.Discard, io.Discard)
			if took := time.Since(began); took != time.Minute || code != unknownStatus ||
				!errors.Is(err, context.Canceled) || !slices.Contains(attached.calls, "remove") {
				t.Errorf("after %s: %d, %v, %q", took, code, err, attached.calls)
			}
		})
	}
}
