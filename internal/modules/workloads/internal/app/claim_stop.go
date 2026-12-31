// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The starts that the worker has from the server come from the folders of their
// workloads, so that a worker that has started again still knows them.

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// heed stores the stops of an answer, so that a worker that starts again still
// carries them out. Only after that may a report repeat the answer's number.
// A stop with another reservation than the folder's stops nothing. One for a
// start that the server doesn't know only forbids a boot that's still due.
func (r Reporter) heed(ctx context.Context, log *slog.Logger, stops []workloads.Stop) error {
	if len(stops) == 0 {
		return nil
	}

	for _, stop := range stops {
		r.taken.stop(
			workloads.Offer{StartID: stop.StartID, Reservation: stop.Reservation, Number: 0},
		)
	}

	found := r.Folders.Scan(ctx)
	// A folder that's no evidence may be the one of a stop.
	failed := errors.Join(found.Unread...)

	for _, stop := range stops {
		for _, start := range found.Starts {
			if start.StartID == stop.StartID {
				failed = errors.Join(failed, r.heedOne(ctx, log, start, stop))
			}
		}
	}

	return failed
}

// heedOne stores the reason of a stop that names the start of a folder.
func (r Reporter) heedOne(
	ctx context.Context, log *slog.Logger, start workloads.Folder, stop workloads.Stop,
) error {
	switch {
	case start.Answer != "" || start.RecordedEnd() ||
		start.Cause != nil && !start.Cause.ShortenedBy(stop.Grace):
	case stop.Unknown && !start.Waits(): // Nothing destroys what runs.
	case start.Reservation != stop.Reservation:
		log.WarnContext(ctx, "a stop names another reservation, so it stops nothing",
			"start", stop.StartID, "stop_reservation", stop.Reservation,
			"reservation", start.Reservation)
	default:
		return r.Folders.Cause(ctx, start, workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(), Signal: stop.Signal, Grace: stop.Grace,
		})
	}

	return nil
}

// limit stores that a start's deadline or time to live is over, from the times
// of its stored receipt, so that the next look stops it. A worker that was off
// meanwhile finds the same.
func (d *delivery) limit(ctx context.Context, start workloads.Folder) {
	now := time.Now()

	reason := start.Overdue(now)
	if reason == "" {
		return
	}

	d.work.start(ctx, "limit "+start.Dir, func() error {
		return d.Folders.Cause(ctx, start, workloads.Cause{
			Reason: reason, At: now, Grace: workloads.DefaultTerminationGrace,
		})
	}, func(err error) {
		d.log.WarnContext(ctx, "the end of a start's time not recorded",
			"start", start.StartID, "error", err)
	})
}

// halt has the machine of a start with a stored reason stopped.
func (d *delivery) halt(ctx context.Context, start workloads.Folder) {
	if start.Cause == nil || !start.Held || start.Answer != "" {
		return
	}

	// A stop that was shortened has a turn of its own, beside the one that still
	// waits for the longer grace.
	d.work.start(ctx, "stop "+start.Dir+" "+start.Cause.Grace.String(),
		func() error { return d.Folders.Stop(ctx, start) },
		func(err error) {
			d.log.WarnContext(ctx, "virtual machine not stopped",
				"start", start.StartID, "error", err)
		})
}

// boot needs a stored receipt and an accepted report of this worker run.
// The driver rechecks the folder before recording its attempt.
func (d *delivery) boot(ctx context.Context, sender *workloads.Claim, start workloads.Folder) {
	if !dueToBoot(start, time.Now()) || sender == nil || d.Gate == nil ||
		!d.Hypervisor.RunsWorkloads() ||
		d.work.running("claim "+start.Dir) {
		return
	}

	d.work.start(ctx, "boot "+start.Dir,
		func() error { return d.Folders.Boot(ctx, start, d.free) },
		func(err error) {
			d.log.WarnContext(ctx, "start not booted", "start", start.StartID, "error", err)
		})
}

func dueToBoot(start workloads.Folder, now time.Time) bool {
	return start.Claimed && start.Unbooted && !start.Held && start.Cause == nil &&
		start.Answer == "" && !start.RecordedEnd() && start.Overdue(now) == ""
}

// free says whether a start may boot now.
func (d *delivery) free(ctx context.Context) bool {
	return !d.taken.holds() && d.Gate.Free(ctx)
}
