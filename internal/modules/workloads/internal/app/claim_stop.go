// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The instances that the worker has from the server come from the folders of their
// workloads, so that a worker that has started again still knows them.

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// heed stores the stops of an answer, so that a worker that starts again still
// carries them out. Only after that may a report repeat the answer's number.
// A stop with another reservation than the folder's stops nothing. One for a
// instance that the server doesn't know only forbids a boot that's still due.
func (r Reporter) heed(ctx context.Context, log *slog.Logger, stops []workloads.Stop) error {
	if len(stops) == 0 {
		return nil
	}

	for _, stop := range stops {
		offer := workloads.Offer{
			InstanceID: stop.InstanceID, Reservation: stop.Reservation, Number: 0,
		}
		r.taken.stop(offer)

		if !stop.Unknown { // Nobody asked for that one.
			r.taken.ask(offer, stop.Grace)
		}
	}

	found := r.Folders.Scan(ctx)
	// A folder that's no evidence may be the one of a stop.
	failed := errors.Join(found.Unread...)

	for _, stop := range stops {
		for _, instance := range found.Instances {
			if instance.InstanceID == stop.InstanceID {
				failed = errors.Join(failed, r.heedOne(ctx, log, instance, stop))
			}
		}
	}

	return failed
}

// heedOne stores the reason of a stop that names the instance of a folder.
func (r Reporter) heedOne(
	ctx context.Context, log *slog.Logger, instance workloads.Folder, stop workloads.Stop,
) error {
	switch {
	case instance.Answer != "" || instance.Cause != nil || instance.RecordedEnd():
	case stop.Unknown && !instance.Waits(): // Nothing destroys what runs.
	case instance.Reservation != stop.Reservation:
		log.WarnContext(ctx, "a stop names another reservation, so it stops nothing",
			"instance", stop.InstanceID, "stop_reservation", stop.Reservation,
			"reservation", instance.Reservation)
	default:
		return r.Folders.Cause(ctx, instance, workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(), Grace: stop.Grace,
		})
	}

	return nil
}

// limit stores that an instance's deadline or time to live is over, from the times
// of its stored receipt, so that the next look stops it. A worker that was off
// meanwhile finds the same.
func (d *delivery) limit(ctx context.Context, instance workloads.Folder) {
	now := time.Now()

	reason := instance.Overdue(now)
	if reason == "" {
		return
	}

	d.work.start(ctx, "limit "+instance.Dir, func() error {
		return d.Folders.Cause(ctx, instance, workloads.Cause{
			Reason: reason, At: now, Grace: workloads.DefaultTerminationGrace,
		})
	}, func(err error) {
		d.log.WarnContext(ctx, "the end of an instance's time not recorded",
			"instance", instance.InstanceID, "error", err)
	})
}

// halt has the machine of an instance with a stored reason stopped, or of one whose
// command has ended if somebody asks. After another last word of the server, the
// machine stays, unless the server removed the worker.
func (d *delivery) halt(ctx context.Context, instance workloads.Folder) {
	if instance.Cause == nil && !instance.RecordedEnd() || !instance.Held ||
		instance.Answer != "" && instance.Answer != domain.RemovedAnswer {
		return
	}

	if instance.Cause != nil {
		d.end(ctx, "stop ", instance)

		if !instance.Cause.Limit() {
			return
		}
	}

	// The stored reason of a limit stays, so a stop that somebody asks for
	// meanwhile goes to the supervisor beside it, with its own shorter time. A
	// command that ended by itself has no reason, and gets none, so that its
	// outcome stays. Its supervisor may still collect the patch.
	grace, asked := d.taken.asked(workloads.Offer{
		InstanceID: instance.InstanceID, Reservation: instance.Reservation, Number: 0,
	})
	if instance.Answer == domain.RemovedAnswer {
		grace, asked = workloads.DefaultTerminationGrace, true
	}

	if asked {
		instance.Cause = &workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(), Grace: grace,
		}
		d.end(ctx, "asked stop ", instance)
	}
}

// end stops the machine of instance, one stop at a time for each kind.
func (d *delivery) end(ctx context.Context, kind string, instance workloads.Folder) {
	d.work.start(ctx, kind+instance.Dir,
		func() error { return d.Folders.Stop(ctx, instance, d.run) },
		func(err error) {
			if d.turnedAway(ctx, instance, err) {
				return
			}

			d.log.WarnContext(ctx, "virtual machine not stopped",
				"instance", instance.InstanceID, "error", err)
		})
}

// boot needs a stored receipt and an accepted report of this worker run.
// The driver rechecks the folder before recording its attempt.
func (d *delivery) boot(ctx context.Context, sender *workloads.Claim, instance workloads.Folder) {
	if !dueToBoot(instance, time.Now()) || sender == nil || d.Gate == nil || d.Instances == nil ||
		!d.Hypervisor.RunsWorkloads() ||
		d.work.running("claim "+instance.Dir) {
		return
	}

	claim := *sender
	claim.InstanceID, claim.Reservation = instance.InstanceID, instance.Reservation

	d.work.start(ctx, "boot "+instance.Dir,
		func() error {
			err := d.Folders.Boot(ctx, instance, claim.Run, d.free, d.reissue(claim))
			if err == nil {
				d.adopted.add(instance.Dir) // It knows the run already.
			}

			return err
		},
		func(err error) {
			d.log.WarnContext(
				ctx,
				"instance not booted",
				"instance",
				instance.InstanceID,
				"error",
				err,
			)
		})
}

func dueToBoot(instance workloads.Folder, now time.Time) bool {
	return instance.Claimed && instance.Unbooted && !instance.Held && instance.Cause == nil &&
		!instance.NeedsInput() &&
		instance.Answer == "" && !instance.RecordedEnd() && instance.Overdue(now) == ""
}

// reissue asks the server for what the supervisor of the claimed instance needs. A boot
// calls it right before it starts the supervisor, and again while the server doesn't
// answer.
func (d *delivery) reissue(
	claim workloads.Claim,
) func(context.Context) (handover.Access, error) {
	return func(ctx context.Context) (handover.Access, error) {
		given, err := d.Instances.Reissue(ctx, claim)
		_, refused := errors.AsType[workloads.RefusalError](err)

		switch {
		case errors.Is(err, workloads.ErrRunSuperseded):
			// As after such a report: a newer program of this worker has the work.
			d.taken.offer(nil)
			d.taken.hold(true)
			note(ctx, d.log, err)
		case refused || errors.Is(err, workloads.ErrInstanceEnded):
			d.log.InfoContext(ctx, "the server gives no token for an instance, so it "+
				"doesn't boot", "instance", claim.InstanceID, "answer", err)
		}

		return given, err
	}
}

// free says whether an instance may boot now.
func (d *delivery) free(ctx context.Context) bool {
	return !d.taken.holds() && d.Gate.Free(ctx)
}
