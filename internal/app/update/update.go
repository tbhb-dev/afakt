// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// State is what afaktup remembers between runs.
type State interface {
	// Load returns an empty record if there's none that makes sense.
	Load() Record
	Save(record Record) error
}

// Record is how the last run ended. Every version of afaktup reads what an earlier
// one wrote, and nobody is there to delete it on an unattended host. So this is
// the one exception to "no old formats": fields only get added, and a record that
// can't be read is empty.
//
//nolint:tagliatelle // As the CLI's own JSON.
type Record struct {
	LastRun time.Time `json:"last_run,omitzero"`
	Error   string    `json:"error,omitempty"`
	// The rest is about the release that failed, and only that one waits.
	Release  string    `json:"release,omitempty"`
	Failures int       `json:"failures,omitempty"`
	RetryAt  time.Time `json:"retry_at,omitzero"`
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
	ErrWaiting = errors.New("waiting after a failed update")

	errUnfinished = errors.New("the update still runs, or it stopped before its end")
)

// Update moves an installation to the newest release, and returns the version
// whose afakt runs afterwards. A release that failed gets another try after a
// while, later each time. A newer one doesn't wait.
func (u Updater) Update(ctx context.Context) (string, error) {
	unlock, err := u.Folders.Lock(ctx)
	if err != nil {
		return "", fmt.Errorf("update: %w", err)
	}
	defer unlock()

	current, updater, err := u.linked()
	if err == nil && current == "" {
		err = ErrNotInstalled
	}

	if err != nil {
		return "", fmt.Errorf("update: %w", err)
	}

	before := u.State.Load()

	// Also during a wait: that costs little, and it's how a newer release gets found.
	release, err := u.Releases.Newest(ctx)
	if err != nil {
		return "", errors.Join(fmt.Errorf("update: %w", err), u.unread(ctx, before, err))
	}

	switch {
	case !moves(release, current, updater):
		// The version before stays until the next release, as a way back by hand.
		return current, u.save(Record{}, nil) //nolint:exhaustruct_v5 // Nothing to add.
	case before.Release == release.Version() && u.waits(before):
		return "", fmt.Errorf(
			`update: %w until %s ("afaktup install" tries now): %s`,
			ErrWaiting,
			before.RetryAt.Local().
				Format(time.TimeOnly),
			before.Error,
		) //nolint:gosmopolitan // Read.
	default:
		return u.try(ctx, release, before)
	}
}

// moves reports whether a link is missing or older than release.
func moves(release Release, current, updater string) bool {
	return newer(release, current) || newer(release, updater)
}

// linked returns the versions whose afakt and afaktup run.
func (u Updater) linked() (string, string, error) {
	current, currentErr := u.Programs.Current()
	updater, updaterErr := u.Programs.Updater()

	return current, updater, errors.Join(currentErr, updaterErr)
}

// waits reports whether it's too early for another try. A time that's further ahead
// than any wait comes from a clock that was wrong.
func (u Updater) waits(before Record) bool {
	wait := before.RetryAt.Sub(u.Now())

	return wait > 0 && wait <= lastWait
}

// unread remembers that the list couldn't be read. That cost little, so it sets no
// wait. During a wait, the release that failed says more.
func (u Updater) unread(ctx context.Context, before Record, failed error) error {
	if u.waits(before) || errors.Is(ctx.Err(), context.Canceled) {
		return nil
	}

	before.RetryAt = time.Time{}

	return u.save(before, failed)
}

// try brings the installation to release. It counts the run as failed until it's
// over, so that one that gets killed waits too.
func (u Updater) try(ctx context.Context, release Release, before Record) (string, error) {
	var failed Record

	failed.Release = release.Version()
	if before.Release == failed.Release {
		failed.Failures = before.Failures
	}

	wait := min(firstWait<<min(failed.Failures, doublings), lastWait)
	failed.Failures++
	failed.RetryAt = u.Now().UTC().Add(wait)

	var current string

	err := u.save(failed, errUnfinished)
	if err == nil {
		current, err = u.apply(ctx, release, false)
	}

	switch {
	case err == nil:
		return current, u.save(Record{}, nil) //nolint:exhaustruct_v5 // Nothing to add.
	// A person or the system stopped it. An interrupted trial reports another error.
	case errors.Is(ctx.Err(), context.Canceled):
		return "", errors.Join(
			fmt.Errorf("update to %s: %w", failed.Release, ctx.Err()), u.State.Save(before),
		)
	default:
		err = fmt.Errorf("update to %s: %w", failed.Release, err)
		failed.RetryAt = u.Now().UTC().Add(wait) // The wait starts after the try.

		return "", errors.Join(err, u.save(failed, err))
	}
}

// forgive lets the next update try at once. It claims no update: only one that ran
// says so.
func (u Updater) forgive() error {
	if u.State.Load().Error == "" {
		return nil
	}

	//nolint:exhaustruct_v5,wrapcheck // An empty one, and the caller names the release.
	return u.State.Save(Record{})
}

// save remembers how a run ended.
func (u Updater) save(record Record, failed error) error {
	record.LastRun, record.Error = u.Now().UTC(), ""
	if failed != nil {
		record.Error = failed.Error()
	}

	err := u.State.Save(record)
	if err != nil {
		return fmt.Errorf("remember this run: %w", err)
	}

	return nil
}
