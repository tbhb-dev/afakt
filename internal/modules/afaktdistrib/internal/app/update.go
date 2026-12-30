// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update

import (
	"context"
	"errors"
	"fmt"
	"time"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// State is what afaktup remembers between runs.
type State interface {
	// Load returns an empty record if there's none that makes sense.
	Load(ctx context.Context) release.Record
	Save(ctx context.Context, record release.Record) error
}

const (
	firstWait = 10 * time.Minute
	lastWait  = time.Hour
	doublings = 3 // Enough to get from one to the other.
)

var (
	// ErrNotInstalled asks for the first install.
	ErrNotInstalled = errors.New(`afakt isn't installed: run "afaktup install"`)
	// ErrWaiting reports a run that changed nothing, because earlier ones failed.
	ErrWaiting = errors.New("last update failed")

	errUnfinished = errors.New("the update still runs, or it stopped before its end")
)

// Update moves an installation to the newest release, and returns the version
// whose afakt runs afterwards. A release that failed gets another try after a
// while, later each time. A newer one doesn't wait. It leaves the commands as they
// are: only [Updater.Install] adds them.
func (u Updater) Update(whole context.Context) (string, error) {
	ctx, stop := u.Limit(whole)
	defer stop()

	lock, err := u.Installation.Lock(ctx, u.Notices)
	if err != nil {
		return "", fmt.Errorf("update: %w", err)
	}
	defer lock.Unlock(context.WithoutCancel(ctx))

	current, updater, err := u.linked(ctx)
	if err == nil && current == "" {
		err = ErrNotInstalled
	}

	if err != nil {
		return "", fmt.Errorf("update: %w", err)
	}

	before := u.State.Load(ctx)

	// Also during a wait: that costs little, and it's how a newer release gets found.
	newest, err := u.newest(ctx)
	if err != nil {
		return "", errors.Join(fmt.Errorf("update: %w", err), u.unread(ctx, before, err))
	}

	now := u.Now()
	wait := retryWait(before, now)

	switch {
	case !moves(newest.Version, current, updater):
		// The version before stays until the next release, as a way back by hand.
		//nolint:exhaustruct_v5 // Nothing to add.
		return current, u.save(ctx, release.Record{}, nil)
	case before.Release == newest.Version && wait > 0:
		return "", waitingError(before, wait, now.Location())
	default:
		return u.try(ctx, whole, newest, before)
	}
}

func waitingError(before release.Record, wait time.Duration, zone *time.Location) error {
	until := before.RetryAt.In(zone).Format("15:04 MST")
	minutes := (wait + time.Minute - 1) / time.Minute
	unit := "minutes"

	if minutes == 1 {
		unit = "minute"
	}

	return fmt.Errorf(`tries again in %d %s, at %s ("afaktup install" tries now): %w: %s`,
		minutes, unit, until, ErrWaiting, before.Error)
}

// retryWait returns the remaining wait. A time that's further ahead than any
// wait comes from a clock that was wrong.
func retryWait(before release.Record, now time.Time) time.Duration {
	wait := before.RetryAt.Sub(now)
	if wait > lastWait {
		return 0
	}

	return max(0, wait)
}

// unread remembers that the list couldn't be read. That cost little, so it sets no
// wait. During a wait, the release that failed says more.
func (u Updater) unread(ctx context.Context, before release.Record, failed error) error {
	if retryWait(before, u.Now()) > 0 || errors.Is(ctx.Err(), context.Canceled) {
		return nil
	}

	return u.save(ctx, before, failed)
}

// try brings the installation to a release. It counts the run as failed until it's
// over, so that one that gets killed waits too.
func (u Updater) try(
	ctx, whole context.Context, listed release.Release, before release.Record,
) (string, error) {
	var failed release.Record

	failed.Release = listed.Version
	if before.Release == failed.Release {
		failed.Failures = before.Failures
	}

	wait := min(firstWait<<min(failed.Failures, doublings), lastWait)
	repair := failed.Failures == 1
	failed.Failures++
	failed.RetryAt = u.Now().UTC().Add(wait)

	var current string

	err := u.save(ctx, failed, errUnfinished)
	if err == nil {
		current, err = u.apply(ctx, whole, listed, repair, leave)
	}

	switch {
	case err == nil:
		//nolint:exhaustruct_v5 // Nothing to add.
		return current, u.save(ctx, release.Record{}, nil)
	// A person or the system stopped it. An interrupted trial reports another error.
	case errors.Is(whole.Err(), context.Canceled):
		return "", errors.Join(whole.Err(), u.State.Save(context.WithoutCancel(ctx), before))
	default:
		err = fmt.Errorf("update to %s: %w", failed.Release, err)
		failed.RetryAt = u.Now().UTC().Add(wait) // The wait starts after the try.

		return "", errors.Join(err, u.save(ctx, failed, err))
	}
}

// leave stands in for a link during an update. Nobody watches one, and a person may
// have removed a command, or put a file of their own in its place.
func leave(context.Context, release.Program) error { return nil }

// save remembers how a run ended, also after its time is up.
func (u Updater) save(ctx context.Context, record release.Record, failed error) error {
	record.LastRun, record.Error = u.Now().UTC(), ""
	if failed != nil {
		record.Error = failed.Error()
	}

	return errors.Join(u.State.Save(context.WithoutCancel(ctx), record))
}
