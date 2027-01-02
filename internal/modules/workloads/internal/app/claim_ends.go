// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The worker tells the server how each instance from it ran, from the folders of the
// workloads, and needs no workflow for that.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Ends tells the server how claimed instances ran. A [workloads.RefusalError] is its last
// word about an instance, and after any other error the message goes again.
type Ends interface {
	Outcome(ctx context.Context, report workloads.OutcomeReport) error
	End(ctx context.Context, report workloads.EndReport) error
	StorePatch(ctx context.Context, upload workloads.PatchUpload, body io.Reader) error
	AppendOutput(
		ctx context.Context,
		part workloads.OutputPart,
		body io.Reader,
	) (workloads.OutputAnswer, error)
}

// delivery does the work that the folders of the instances call for.
type delivery struct {
	Reporter

	log  *slog.Logger
	work attempts
	// told has the folders whose outcome the server has taken in this run, and
	// cleaned those whose cleanup has succeeded.
	told, cleaned marks
	// turned has the instances whose supervisor has refused this run, and the log
	// says so.
	turned marks
	// sent has how far the output of each stream is sent.
	sent progresses
}

// deliver does that work until ctx ends. It sends to the server only while claim
// says who the worker is to the server: nil until the server has taken a report.
func (r Reporter) deliver(
	ctx context.Context, log *slog.Logger, claim func() *workloads.Claim,
) {
	work := new(delivery)
	work.Reporter, work.log = r, log

	defer work.work.wait()

	for ctx.Err() == nil {
		work.pass(ctx, claim())

		select {
		case <-ctx.Done():
		case <-time.After(glance):
		}
	}
}

// pass follows each durable instance before taking a fresh offer.
func (d *delivery) pass(ctx context.Context, sender *workloads.Claim) {
	found := d.Folders.Scan(ctx)

	for _, instance := range found.Instances {
		d.clean(ctx, instance)
		d.drop(ctx, instance)
		d.limit(ctx, instance)
		d.adopt(ctx, instance)
		d.halt(ctx, instance)

		if len(found.Unread) == 0 {
			d.boot(ctx, sender, instance)
		}

		if sender != nil && instance.Answer == "" {
			d.claim(ctx, *sender, instance)
			d.input(ctx, *sender, instance)
			d.send(ctx, *sender, instance)
		}
	}

	if sender != nil && d.Instances != nil && d.Gate != nil && !d.work.running(prepareKey) &&
		!d.taken.holds() {
		d.take(ctx, *sender, found)
	}
}

// clean has a dead instance's virtual machine proven gone, and the room of its
// disk released. An instance that its supervisor cleaned up gets this once, too.
func (d *delivery) clean(ctx context.Context, instance workloads.Folder) {
	ended := instance.Dir + instance.InstanceID
	if instance.Held || instance.Waits() || d.cleaned.has(ended) {
		return
	}

	d.work.start(ctx, "clean "+instance.Dir, func() error {
		err := d.Folders.Clean(ctx, instance)
		if err == nil {
			d.cleaned.add(ended)
		}

		return errors.Join(err)
	}, func(err error) {
		d.log.WarnContext(ctx, "dead instance not cleaned up",
			"folder", instance.Dir, "error", err)
	})
}

// send sends what's due for an instance: its end once the virtual machine is gone,
// and before that its output as it grows, and its outcome, once. Its patch goes
// between the rest of its output and its end. Each message has a turn of its own,
// so that none waits behind one that the server doesn't answer. The output, the
// patch, and the end share theirs, so that two never send one part.
func (d *delivery) send(ctx context.Context, sender workloads.Claim, instance workloads.Folder) {
	sender.InstanceID, sender.Reservation = instance.InstanceID, instance.Reservation
	failed := func(err error) {
		d.log.WarnContext(ctx, "the server didn't take a message about an instance",
			"instance", instance.InstanceID, "error", err)
	}
	turn := "output and end " + instance.Dir
	d.sendLive(ctx, sender, instance, turn, failed)

	result, decided := instance.Result()
	if !decided || !instance.Gone && d.told.has(instance.Dir) {
		return
	}

	if !instance.Gone {
		d.work.start(ctx, "outcome "+instance.Dir, func() error {
			// The supervisor can still be draining output. The end reports its size.
			err := d.Ends.Outcome(ctx, workloads.OutcomeReport{Claim: sender, Result: result})
			if err == nil {
				d.told.add(instance.Dir)

				return nil
			}

			return d.refused(ctx, instance, err)
		}, failed)

		return
	}

	d.work.start(ctx, turn, func() error {
		err := d.sendOutput(ctx, sender, instance, &result)
		if err != nil {
			return d.refused(ctx, instance, err)
		}

		// The end waits until the server has the patch, or never takes it.
		patch, err := d.sendPatch(ctx, sender, instance)
		if err != nil {
			return d.refused(ctx, instance, err)
		}

		end := workloads.EndReport{
			Claim: sender, Result: result, CreationMarker: instance.Marker, PatchFailure: patch,
		}

		err = d.Ends.End(ctx, end)
		if err != nil {
			return d.refused(ctx, instance, err)
		}

		// Without this record, the same end goes again.
		err = d.Folders.Answered(ctx, instance, domain.EndedAnswer)
		if err == nil {
			d.log.InfoContext(
				ctx,
				"the server took the end of an instance",
				"instance",
				instance.InstanceID,
			)
		}

		return errors.Join(err)
	}, failed)
}

// sendPatch sends the patch that the supervisor has left of an instance, and returns
// why the server doesn't get one, if so. A refusal of the patch is final.
func (d *delivery) sendPatch(
	ctx context.Context, claim workloads.Claim, instance workloads.Folder,
) (workloads.PatchFailure, error) {
	kept, err := d.Folders.Patch(ctx, instance)
	if err != nil || kept.Digest == "" {
		return kept.Failure, errors.Join(err)
	}

	upload := workloads.PatchUpload{Claim: claim, Digest: kept.Digest}

	err = d.Ends.StorePatch(ctx, upload, bytes.NewReader(kept.Data))
	if errors.Is(err, workloads.ErrPatchRefused) || errors.Is(err, workloads.ErrPatchConflict) {
		return workloads.PatchMissing, nil
	}

	return "", errors.Join(err)
}

// sendLive sends the output of an instance that may still run, in the instance's turn.
func (d *delivery) sendLive(
	ctx context.Context, sender workloads.Claim, instance workloads.Folder,
	turn string, failed func(error),
) {
	if instance.Gone || !instance.Claimed {
		return
	}

	d.work.start(ctx, turn, func() error { return d.liveOutput(ctx, sender, instance) }, failed)
}

// refused records a refusal, after which nothing about the instance goes to the
// server anymore. It returns any other error.
func (d *delivery) refused(ctx context.Context, instance workloads.Folder, err error) error {
	refusal, final := errors.AsType[workloads.RefusalError](err)
	if !final {
		return err
	}

	err = d.Folders.Answered(ctx, instance, refusal.Answer)
	if err == nil {
		d.log.WarnContext(ctx, "the server takes nothing about an instance, and its files stay",
			"instance", instance.InstanceID, "answer", refusal.Answer, "folder", instance.Dir)
	}

	return errors.Join(err)
}
