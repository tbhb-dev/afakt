// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	// watchInterval separates two looks at the reservations.
	watchInterval = 5 * time.Second
	// temporalLimit is how long one question to Temporal may take.
	temporalLimit = 5 * time.Second
)

// Temporal says when workers last asked for work.
type Temporal interface {
	Healthy(ctx context.Context) bool
	// LastPoll returns when the poller with this identity last asked the queue
	// for work, or zero if Temporal knows of no such poller.
	LastPoll(ctx context.Context, queue, identity string) (time.Time, error)
}

// Watcher looks at the reservations and the marked workers.
type Watcher struct {
	store    ReservationStore
	temporal Temporal
	// watching is when the watcher began, and answering since when Temporal has
	// answered without a gap.
	watching, answering time.Time
	away                bool
}

// NewWatcher returns a watcher that counts from watching.
func NewWatcher(d Deps, watching time.Time) *Watcher {
	return &Watcher{
		store: d.Store, temporal: d.Queue,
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

	err := w.withdrawStale(ctx, now, answering)
	if !healthy {
		return errors.Join(err)
	}

	return errors.Join(err, w.clear(ctx))
}

// withdrawStale takes back each reservation that has gone silent or got no
// further at now, as [domain.TakeBack] says. A silent worker leaves the start as
// it was. A preparation that got no further delays the next try, as a refusal
// does. A worker that reports and hasn't listed the start also gets the mark that
// it takes no work, and the start's next try isn't delayed, because the start did
// nothing wrong.
func (w *Watcher) withdrawStale(ctx context.Context, now, answering time.Time) error {
	reserved, err := w.store.ReservedStarts(ctx)
	if err != nil {
		return errors.Join(err)
	}

	var failed []error

	for _, start := range reserved {
		failed = append(failed, w.store.InTx(ctx, func(ctx context.Context) error {
			return w.judge(ctx, start, now, answering)
		}))
	}

	return errors.Join(failed...)
}

// judge reads a reservation again under its locks, and takes it back if it's
// due. One that has changed meanwhile waits for the next look.
func (w *Watcher) judge(
	ctx context.Context, seen domain.StartRecord, now, answering time.Time,
) error {
	worker, err := w.store.LockWorker(ctx, seen.WorkerID)
	if err == nil {
		_, err = w.store.LockWorkload(ctx, seen.WorkloadID)
	}

	var start domain.StartRecord

	if err == nil {
		start, err = w.store.LockStart(ctx, seen.ID)
	}

	if err != nil {
		return errors.Join(err)
	}

	if start.State != workloads.StartReserved || start.WorkerID != seen.WorkerID || worker.Removed {
		return nil
	}

	verdict := domain.TakeBack(domain.ReservationOf(start, worker), now, w.watching, answering)

	return w.take(ctx, start, worker, verdict, now)
}

// take writes what becomes of a locked reservation.
func (w *Watcher) take(
	ctx context.Context, start domain.StartRecord, worker domain.WorkerRow,
	verdict workloads.Verdict, now time.Time,
) error {
	switch verdict {
	case workloads.Keeps:
		return nil
	case workloads.Silent:
		start = domain.Withdraw(start)
	case workloads.Stalled:
		start = domain.RefuseStart(start, worker.Name, domain.NoProgress, "", now)
	case workloads.Unlisted:
		err := w.store.MarkNotPolling(ctx, start.WorkerID, now)
		if err != nil {
			return errors.Join(err)
		}

		start = domain.Withdraw(start)
	}

	return errors.Join(w.store.SaveStart(ctx, start))
}

func (w *Watcher) clear(ctx context.Context) error {
	marked, err := w.store.NotPolling(ctx)
	if err != nil {
		return fmt.Errorf("read the marked workers: %w", err)
	}

	var failed []error

	for _, one := range marked {
		ask, cancel := context.WithTimeout(ctx, temporalLimit)
		last, err := w.temporal.LastPoll(ask, domain.PollQueue(one.ID), one.ID)

		cancel()

		if err == nil && last.After(one.Since) {
			err = w.store.ClearNotPolling(ctx, one.ID, one.Since)
		}

		failed = append(failed, err)
	}

	return errors.Join(failed...)
}

// Watch looks at once and then every few seconds, until ctx ends or somebody
// calls the function that it returns, which also waits for the last look. Only
// a server with the lock on its database may call it. Without a store, it does
// nothing.
func Watch(ctx context.Context, log *slog.Logger, deps Deps) func() {
	if deps.Store == nil {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		NewWatcher(deps, time.Now()).run(ctx, log)
	}()

	return func() { cancel(); <-done }
}

func (w *Watcher) run(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	said := ""

	for ctx.Err() == nil {
		err := w.Look(ctx, time.Now())
		said = noteLook(ctx, log, said, err)

		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// noteLook logs one line for each new failure, and none for the end of the server.
// It returns what the last look said.
func noteLook(ctx context.Context, log *slog.Logger, said string, err error) string {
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
