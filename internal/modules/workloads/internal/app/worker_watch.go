// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// watchInterval separates two looks at the reservations.
const watchInterval = 5 * time.Second

// Watcher looks at reservations that have gone silent or made no progress.
type Watcher struct {
	store    ReservationStore
	watching time.Time
}

// NewWatcher returns a watcher that counts from watching.
func NewWatcher(d Deps, watching time.Time) *Watcher {
	return &Watcher{store: d.Store, watching: watching}
}

// Look takes back reservations that have gone silent or made no progress.
// A preparation that made no progress waits before its next try.
func (w *Watcher) Look(ctx context.Context, now time.Time) error {
	reserved, err := w.store.ReservedStarts(ctx)
	if err != nil {
		return errors.Join(err)
	}

	var failed []error

	for _, start := range reserved {
		failed = append(failed, w.store.InTx(ctx, func(ctx context.Context) error {
			return w.judge(ctx, start, now)
		}))
	}

	return errors.Join(failed...)
}

// judge reads a reservation again under its locks, and takes it back if it's
// due. One that has changed meanwhile waits for the next look.
func (w *Watcher) judge(
	ctx context.Context, seen domain.StartRecord, now time.Time,
) error {
	worker, err := w.store.LockWorker(ctx, seen.WorkerID)

	var workload workloads.WorkloadRecord

	if err == nil {
		workload, err = w.store.LockWorkload(ctx, seen.WorkloadID)
	}

	var start domain.StartRecord

	if err == nil {
		start, err = w.store.LockStart(ctx, seen.ID)
	}

	if err != nil {
		return errors.Join(err)
	}

	if start.State != workloads.StartReserved || start.WorkerID != seen.WorkerID ||
		start.Reservation != seen.Reservation || worker.Removed {
		return nil
	}

	verdict := domain.ReservationOf(start, worker).Judge(now, w.watching)

	return w.take(ctx, workload, start, worker, verdict, now)
}

// take writes what becomes of a locked reservation.
func (w *Watcher) take(
	ctx context.Context, workload workloads.WorkloadRecord, start domain.StartRecord,
	worker domain.WorkerRow, verdict workloads.Verdict, now time.Time,
) error {
	switch verdict {
	case workloads.Keeps:
		return nil
	case workloads.Silent:
		start = domain.Withdraw(start)
	case workloads.Stalled, workloads.Unlisted:
		start = domain.RefuseStart(start, worker.Name, domain.NoProgress, "", now)
	}

	return saveStart(ctx, w.store, workload, start)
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
