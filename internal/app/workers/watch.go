// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

const (
	// watchInterval separates two looks at the reservations.
	watchInterval = 5 * time.Second
	// temporalLimit is how long one question to Temporal may take.
	temporalLimit = 5 * time.Second
)

// Reservations is the database's side of the job that takes reservations back.
type Reservations interface {
	// WithdrawStale takes back each reservation that's due at now, for a server
	// that has watched since watching and has had Temporal since answering, which
	// is zero while Temporal doesn't answer.
	WithdrawStale(ctx context.Context, now, watching, answering time.Time) error
	// NotPolling returns the workers that are marked as taking no work.
	NotPolling(ctx context.Context) ([]worker.Unpolled, error)
	// ClearNotPolling removes a worker's mark, if it's still the one from since.
	ClearNotPolling(ctx context.Context, id string, since time.Time) error
}

// Temporal says when workers last asked for work.
type Temporal interface {
	Healthy(ctx context.Context) bool
	// LastPoll returns when the poller with this identity last asked the queue
	// for work, or zero if Temporal knows of no such poller.
	LastPoll(ctx context.Context, queue, identity string) (time.Time, error)
}

// Watcher looks at the reservations and the marked workers.
type Watcher struct {
	reservations Reservations
	temporal     Temporal
	// watching is when the watcher began, and answering since when Temporal has
	// answered without a gap.
	watching, answering time.Time
	away                bool
}

// NewWatcher returns a watcher that counts from watching.
func NewWatcher(reservations Reservations, temporal Temporal, watching time.Time) *Watcher {
	return &Watcher{
		reservations: reservations, temporal: temporal,
		watching: watching, answering: watching, away: false,
	}
}

// Look takes back what's due at now, and then clears the mark of each worker
// that has asked for work since it got it. While Temporal doesn't answer, it
// marks and clears no worker.
func (w *Watcher) Look(ctx context.Context, now time.Time) error {
	ask, cancel := context.WithTimeout(ctx, temporalLimit)
	healthy := w.temporal.Healthy(ask)

	cancel()

	var answering time.Time

	switch {
	case !healthy:
		w.away = true
	case w.away:
		w.away, w.answering, answering = false, now, now
	default:
		answering = w.answering
	}

	err := w.reservations.WithdrawStale(ctx, now, w.watching, answering)
	if !healthy {
		return errors.Join(err)
	}

	return errors.Join(err, w.clear(ctx))
}

func (w *Watcher) clear(ctx context.Context) error {
	marked, err := w.reservations.NotPolling(ctx)
	if err != nil {
		return fmt.Errorf("read the marked workers: %w", err)
	}

	var failed []error

	for _, one := range marked {
		ask, cancel := context.WithTimeout(ctx, temporalLimit)
		last, err := w.temporal.LastPoll(ask, worker.PollQueue(one.ID), one.ID)

		cancel()

		if err == nil && last.After(one.Since) {
			err = w.reservations.ClearNotPolling(ctx, one.ID, one.Since)
		}

		failed = append(failed, err)
	}

	return errors.Join(failed...)
}

// Watch looks at once and then every few seconds, until ctx ends or somebody
// calls the function that it returns, which also waits for the last look. Only
// a server with the lock on its database may call it.
func Watch(
	ctx context.Context, log *slog.Logger, reservations Reservations, temporal Temporal,
) func() {
	if reservations == nil {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		NewWatcher(reservations, temporal, time.Now()).run(ctx, log)
	}()

	return func() { cancel(); <-done }
}

func (w *Watcher) run(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	said := ""

	for ctx.Err() == nil {
		err := w.Look(ctx, time.Now())
		said = note(ctx, log, said, err)

		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// note logs one line for each new failure, and none for the end of the server.
// It returns what the last look said.
func note(ctx context.Context, log *slog.Logger, said string, err error) string {
	switch {
	case ctx.Err() != nil:
		return said
	case err == nil:
		return ""
	case err.Error() != said:
		log.WarnContext(ctx, "couldn't look for silent reservations, and tries again",
			"error", err)
	}

	return err.Error()
}
