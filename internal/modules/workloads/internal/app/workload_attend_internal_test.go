// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// fakeAttached ends its instance and its main process after a time, unless ctx ends first.
type fakeAttached struct {
	Process

	starts, runs                            time.Duration
	followErr, waitErr, removeErr, closeErr error

	followed context.Context //nolint:containedctx // Wait has none.
	calls    []string
}

func (f *fakeAttached) Follow(
	ctx context.Context, _ *workloads.TerminalSize, _, _ io.Writer,
) error {
	f.followed, f.calls = ctx, append(f.calls, "follow")

	select {
	case <-ctx.Done():
		return errors.Join(ctx.Err())
	case <-time.After(f.starts):
		return f.followErr
	}
}

func (f *fakeAttached) Wait() (workloads.Exit, error) {
	select {
	case <-f.followed.Done():
		return workloads.Exit{Code: 0}, errors.Join(f.followed.Err())
	case <-time.After(f.runs):
		return workloads.Exit{Code: 7}, f.waitErr
	}
}

func (*fakeAttached) Stdin() io.WriteCloser { return shut{} }

func (f *fakeAttached) Remove(ctx context.Context) error {
	deadline, limited := ctx.Deadline()
	if ctx.Err() == nil && limited && time.Until(deadline) <= removeLimit {
		f.calls = append(f.calls, removeStep)
	}

	return f.removeErr
}

func (f *fakeAttached) Close() error {
	f.calls = append(f.calls, "close")

	return f.closeErr
}

// Safety: whatever fails or is canceled, and when, the workload is removed once
// with a live, limited context, and then the pipe is closed. Liveness: the end of
// ctx reaches a silent or slowly starting main process at once.
func TestAttachedCleanup(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		fail := func(name string) error {
			return rapid.SampledFrom([]error{nil, io.ErrUnexpectedEOF}).Draw(check, name)
		}
		delay := func(name string) time.Duration {
			return rapid.SampledFrom([]time.Duration{0, time.Second, 2 * time.Second, time.Hour}).
				Draw(check, name)
		}
		attached := &fakeAttached{ //nolint:exhaustruct_v5 // The calls fill the rest.
			followErr: fail("follow"), waitErr: fail("wait"),
			removeErr: fail(removeStep), closeErr: fail("close"),
			starts: delay("starts"), runs: delay("runs"),
		}
		// Between the whole seconds of the fake, so that no two events meet.
		cancelAt := delay("cancel") + time.Second/2

		var (
			code int
			err  error
			took time.Duration
		)

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), cancelAt)
			defer cancel()

			began := time.Now()
			code, err = AttendHeadless(
				ctx,
				attached,
				strings.NewReader("go"),
				io.Discard,
				io.Discard,
			)
			took = time.Since(began)
		})

		ran := attached.followErr == nil && attached.waitErr == nil &&
			attached.starts+attached.runs < cancelAt
		clean := attached.removeErr == nil && attached.closeErr == nil

		if !slices.Equal(attached.calls, []string{"follow", removeStep, "close"}) ||
			(code == 7) != ran || (code == UnknownStatus) == ran || (err == nil) != (ran && clean) || took > cancelAt {
			check.Fatalf("%q: %d, %v; ran %t, took %s", attached.calls, code, err, ran, took)
		}
	})
}

// consumer is a main process that ends once it has read all of its input.
type consumer struct {
	*stubborn

	got   []byte
	ended chan struct{}
}

func (c *consumer) Stdin() io.WriteCloser { return consumerInput{c} }

func (c *consumer) Wait() (workloads.Exit, error) {
	select {
	case <-c.ended:
		return workloads.Exit{Code: 7}, nil
	case <-c.killed:
		return workloads.Exit{Code: domain.KilledStatus}, nil
	}
}

type consumerInput struct{ *consumer }

func (c consumerInput) Write(data []byte) (int, error) {
	c.got = append(c.got, data...)

	return len(data), nil
}

func (c consumerInput) Close() error {
	close(c.ended)

	return nil
}

// attendConsumer returns what the consumer read, and how its wait ended.
func attendConsumer(t *testing.T, stdin io.Reader) ([]byte, int, error) {
	t.Helper()

	var (
		got  []byte
		code int
		err  error
	)

	synctest.Test(t, func(t *testing.T) {
		proc := &consumer{stubborn: newStubborn(nil), got: nil, ended: make(chan struct{})}
		code, err = AttendHeadless(t.Context(), proc, stdin, io.Discard, io.Discard)
		got = proc.got
	})

	return got, code, err
}

// Safety: a main process gets its input unchanged, and never takes a part of it for all
// of it: after a failed read, a kill comes and no end. Liveness: a whole input ends.
func TestAttendedInput(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		input := bytes.Repeat(
			[]byte("afakt\x00\n"),
			rapid.IntRange(0, 40_000).Draw(check, "repeats"),
		)
		whole, broken := bytes.NewReader(input), iotest.ErrReader(io.ErrUnexpectedEOF)

		got, code, err := attendConsumer(t, whole)
		if !bytes.Equal(got, input) || code != 7 || err != nil {
			check.Fatalf("%d of %d bytes, %d, %v", len(got), len(input), code, err)
		}

		whole.Reset(input)

		got, code, err = attendConsumer(t, io.MultiReader(whole, broken))
		if !bytes.Equal(got, input) || code != UnknownStatus ||
			!errors.Is(err, io.ErrUnexpectedEOF) {
			check.Fatalf(
				"%d of %d bytes before a failed read, %d, %v",
				len(got),
				len(input),
				code,
				err,
			)
		}
	})
}
