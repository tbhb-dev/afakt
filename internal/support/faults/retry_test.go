// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	limit     = time.Minute
	operation = "vmimage.resolve"
	registry  = "ghcr.io"
)

var (
	errDiskFull    = errors.New("no space left")
	errHang        = errors.New("wait for the limit")
	errReset       = errors.New("connection reset")
	errSlow        = faults.Wrap(faults.ImageDownloadSlow, registry, errReset)
	errUnreachable = faults.Wrap(faults.ImageRegistryUnreachable, registry, errRefused)
)

// recorder writes each report as a line, and checks the fields that never change.
type recorder struct {
	t     *testing.T
	lines []string
}

func (r *recorder) Report(_ context.Context, report faults.Report) {
	if report.Subject != registry || report.Source != operation || report.Since.IsZero() ||
		time.Since(report.Since) > limit {
		r.t.Errorf("wrong subject, source, or start: %+v", report)
	}

	line := fmt.Sprintf("%s %s %d %s", report.State, report.Fault, report.Tries, report.LastError)
	r.lines = append(r.lines, line)
}

func hang(ctx context.Context) error {
	<-ctx.Done()

	return fmt.Errorf("wait: %w", ctx.Err())
}

// replay returns the results one after the other, and then the last one again. It counts the tries.
func replay(results []error, tries *int) func(context.Context) error {
	return func(ctx context.Context) error {
		*tries++

		result := results[min(*tries, len(results))-1]
		if errors.Is(result, errHang) {
			return hang(ctx)
		}

		return result
	}
}

func TestRetry(t *testing.T) {
	t.Parallel()

	const (
		unreachable = "image-registry-unreachable: ghcr.io: connection refused"
		slow        = "image-download-slow: ghcr.io: connection reset"
		late        = "wait: context deadline exceeded"
		handling    = "handling image-registry-unreachable 1 connection refused"
		ended       = "ended image-registry-unreachable 2 connection refused"
		lost        = "unresolved image-registry-unreachable 3 connection refused"
		gaveUp      = "unresolved image-registry-unreachable 1 connection refused"
		unknown     = "unresolved image-registry-unreachable 2 connection refused"
	)

	for name, item := range map[string]struct {
		allowed int
		results []error // The last one repeats.
		tries   int
		want    string
		reports []string
	}{
		"works at once":  {3, []error{nil}, 1, "", nil},
		"works later":    {3, []error{errUnreachable, nil}, 2, "", []string{handling, ended}},
		"unnamed first":  {3, []error{errDiskFull}, 1, "no space left", nil},
		"unnamed later":  {3, []error{errUnreachable, errDiskFull}, 2, "no space left", []string{handling, unknown}},
		"zero tries":     {0, []error{errUnreachable}, 1, unreachable, []string{gaveUp}},
		"negative tries": {-1, []error{errUnreachable}, 1, unreachable, []string{gaveUp}},
		"never works":    {3, []error{errUnreachable}, 3, unreachable, []string{handling, lost}},
		"another fault": {3, []error{errUnreachable, errSlow}, 3, slow, []string{
			handling, "handling image-download-slow 2 connection reset",
			lost, "unresolved image-download-slow 3 connection reset",
		}},
		"works after two faults": {3, []error{errUnreachable, errSlow, nil}, 3, "", []string{
			handling, "handling image-download-slow 2 connection reset",
			"ended image-registry-unreachable 3 connection refused", "ended image-download-slow 3 connection reset",
		}},
		"another fault in the last try": {2, []error{errUnreachable, errSlow}, 2, slow, []string{
			handling, unknown, "unresolved image-download-slow 2 connection reset",
		}},
		"limit in a try": {3, []error{errUnreachable, errHang}, 2, "image-download-slow: ghcr.io: " + late, []string{
			handling, unknown, "unresolved image-download-slow 2 " + late,
		}},
	} {
		synctest.Test(t, func(t *testing.T) {
			seen, tries, message := &recorder{t: t, lines: nil}, 0, ""

			opts := options(seen, item.allowed, limit)

			err := faults.Retry(t.Context(), opts, replay(item.results, &tries))
			if err != nil {
				message = err.Error()
			}

			if tries != item.tries || message != item.want {
				t.Errorf("%s: got %d tries and %q, want %+v", name, tries, message, item)
			}

			if !slices.Equal(seen.lines, item.reports) {
				t.Errorf("%s: got the reports %q, want %q", name, seen.lines, item.reports)
			}
		})
	}
}

func options(reporter faults.Reporter, tries int, limit time.Duration) faults.Options {
	return faults.Options{
		Operation: operation, Subject: registry, Limit: limit, Tries: tries,
		Fault: faults.ImageDownloadSlow, Reporter: reporter,
	}
}

func refuse(context.Context) error { return errUnreachable }

func TestWaits(t *testing.T) {
	t.Parallel()

	for _, item := range []struct{ limit, shortest, longest time.Duration }{
		// The first wait is 250 milliseconds, the second 500, and each up to a quarter shorter or longer.
		{limit, 562 * time.Millisecond, 938 * time.Millisecond},
		// The limit passes in the first wait.
		{100 * time.Millisecond, 100 * time.Millisecond, 100 * time.Millisecond},
	} {
		synctest.Test(t, func(t *testing.T) {
			seen := &recorder{t: t, lines: nil}
			start := time.Now()
			err := faults.Retry(t.Context(), options(seen, 3, item.limit), refuse)

			if took := time.Since(start); took < item.shortest || took > item.longest {
				t.Errorf("took %s, want %s to %s", took, item.shortest, item.longest)
			}

			if !errors.Is(err, errRefused) || len(seen.lines) != 2 {
				t.Errorf("got %v and %q, want the last error and 2 reports", err, seen.lines)
			}
		})
	}
}

func TestCancel(t *testing.T) {
	t.Parallel()

	for name, delay := range map[string]time.Duration{"in the try": 0, "in the wait": 100 * time.Millisecond} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			seen := &recorder{t: t, lines: nil}

			err := faults.Retry(ctx, options(seen, 3, limit), func(context.Context) error {
				if delay == 0 {
					cancel()
				} else {
					time.AfterFunc(delay, cancel)
				}

				return errUnreachable
			})

			if _, named := faults.Of(err); named || !errors.Is(err, context.Canceled) {
				t.Errorf("%s: got %v, want only the cancel", name, err)
			}

			// Before the cancel, the wait has one report.
			if want := min(int(delay), 1); len(seen.lines) != want {
				t.Errorf("%s: got the reports %q, want %d", name, seen.lines, want)
			}
		})
	}
}

func TestCall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		plain := faults.Options{Operation: operation, Subject: registry, Limit: limit, Tries: 3}

		err := faults.Call(t.Context(), plain, hang)
		if _, named := faults.Of(err); named || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want the plain deadline error", err)
		}

		tries := 0
		count := replay([]error{errUnreachable}, &tries)

		err = faults.Call(t.Context(), plain, count)
		if tries != 1 || !errors.Is(err, errRefused) {
			t.Errorf("%d tries returned %v", tries, err)
		}

		plain.Limit = 0

		err = faults.Call(t.Context(), plain, count)
		if tries != 1 || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("without a limit, %d tries returned %v", tries-1, err)
		}
	})
}

// After the limit, only an error that comes from it gets the caller's fault.
func TestLate(t *testing.T) {
	t.Parallel()

	for result, want := range map[error]bool{errDiskFull: false, os.ErrDeadlineExceeded: true, nil: false} {
		synctest.Test(t, func(t *testing.T) {
			err := faults.Call(t.Context(), options(nil, 1, limit), func(context.Context) error {
				time.Sleep(limit) // It ignores its context.

				return result
			})
			if _, named := faults.Of(err); named != want || !errors.Is(err, result) {
				t.Errorf("%v came back as %v", result, err)
			}
		})
	}
}

type reporterFunc func(faults.Report)

func (f reporterFunc) Report(_ context.Context, report faults.Report) { f(report) }

// The caller cancels while the first of two faults gets reported as unresolved. The subjects come from the errors.
func TestCancelInReport(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		subjects, tries := []string{}, 0
		reporter := reporterFunc(func(report faults.Report) {
			subjects = append(subjects, report.Subject)
			if report.State == faults.Unresolved {
				cancel()
			}
		})

		err := faults.Retry(ctx, options(reporter, 2, limit), replay([]error{
			faults.Wrap(faults.ImageDownloadSlow, "a", errReset),
			faults.Wrap(faults.ImageDownloadSlow, "b", errReset),
		}, &tries))
		if _, named := faults.Of(err); named || !errors.Is(err, context.Canceled) ||
			!slices.Equal(subjects, []string{"a", "a"}) {
			t.Errorf("got %v and reports for %q", err, subjects)
		}
	})
}

func TestNested(t *testing.T) {
	t.Parallel()

	tries := 0

	err := faults.Retry(t.Context(), options(nil, 3, limit), func(ctx context.Context) error {
		tries++

		return faults.Call(ctx, options(nil, 3, limit), refuse)
	})
	if tries != 1 || !errors.Is(err, faults.ErrNested) {
		t.Errorf("%d tries returned %v, want ErrNested after one", tries, err)
	}
}
