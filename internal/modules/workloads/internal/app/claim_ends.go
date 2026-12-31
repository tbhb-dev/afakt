// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The worker tells the server how each start from it ran, from the folders of the
// workloads, and needs no workflow for that.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Ends tells the server how claimed starts ran. A [workloads.RefusalError] is its last
// word about a start, and after any other error the message goes again.
type Ends interface {
	Outcome(ctx context.Context, report workloads.OutcomeReport) error
	End(ctx context.Context, report workloads.EndReport) error
	AppendOutput(
		ctx context.Context,
		part workloads.OutputPart,
		body io.Reader,
	) (workloads.OutputAnswer, error)
}

// delivery does the work that the folders of the starts call for.
type delivery struct {
	Reporter

	log  *slog.Logger
	work attempts
	// told has the folders whose outcome the server has taken in this run.
	told marks
	// sent has how far the output of each stream is sent.
	sent progresses
}

// deliver does that work from the first report on, until ctx ends. It sends to
// the server only while claim says who the worker is to the server: nil until the
// server has taken a report.
func (r Reporter) deliver(
	ctx context.Context, log *slog.Logger, reported <-chan struct{}, claim func() *workloads.Claim,
) {
	select {
	case <-reported:
	case <-ctx.Done():
		return
	}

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

// pass follows each durable start before taking a fresh offer.
func (d *delivery) pass(ctx context.Context, sender *workloads.Claim) {
	found := d.Folders.Scan(ctx)

	for _, start := range found.Starts {
		d.clean(ctx, start)
		d.drop(ctx, start)
		d.limit(ctx, start)
		d.halt(ctx, start)

		if len(found.Unread) == 0 {
			d.boot(ctx, sender, start)
		}

		if sender != nil && start.Answer == "" {
			d.claim(ctx, *sender, start)
			d.input(ctx, *sender, start)
			d.send(ctx, *sender, start)
		}
	}

	if sender != nil && d.Starts != nil && d.Gate != nil && !d.work.running(prepareKey) &&
		!d.taken.holds() {
		d.take(ctx, *sender, found)
	}
}

// clean has a dead start's virtual machine proven gone.
func (d *delivery) clean(ctx context.Context, start workloads.Folder) {
	if start.Held || start.Gone || start.Waits() {
		return
	}

	d.work.start(ctx, "clean "+start.Dir,
		func() error { return d.Folders.Clean(ctx, start) },
		func(err error) {
			d.log.WarnContext(ctx, "virtual machine not proven gone",
				"folder", start.Dir, "error", err)
		})
}

// send sends what's due for a start: its end once the virtual machine is gone,
// and before that its output as it grows, and its outcome, once. Each message has
// a turn of its own, so that none waits behind one that the server doesn't
// answer. The output and the end share theirs, so that two never send one part.
func (d *delivery) send(ctx context.Context, sender workloads.Claim, start workloads.Folder) {
	sender.StartID, sender.Reservation = start.StartID, start.Reservation
	failed := func(err error) {
		d.log.WarnContext(ctx, "the server didn't take a message about a start",
			"start", start.StartID, "error", err)
	}
	turn := "output and end " + start.Dir
	d.sendLive(ctx, sender, start, turn, failed)

	result, decided := start.Result()
	if !decided || !start.Gone && d.told.has(start.Dir) {
		return
	}

	if !start.Gone {
		d.work.start(ctx, "outcome "+start.Dir, func() error {
			// The supervisor can still be draining output. The end reports its size.
			err := d.Ends.Outcome(ctx, workloads.OutcomeReport{Claim: sender, Result: result})
			if err == nil {
				d.told.add(start.Dir)

				return nil
			}

			return d.refused(ctx, start, err)
		}, failed)

		return
	}

	d.work.start(ctx, turn, func() error {
		err := d.sendOutput(ctx, sender, start, &result)
		if err != nil {
			return d.refused(ctx, start, err)
		}

		end := workloads.EndReport{Claim: sender, Result: result, CreationMarker: start.Marker}

		err = d.Ends.End(ctx, end)
		if err != nil {
			return d.refused(ctx, start, err)
		}

		// Without this record, the same end goes again.
		err = d.Folders.Answered(ctx, start, domain.EndedAnswer)
		if err == nil {
			d.log.InfoContext(ctx, "the server took the end of a start", "start", start.StartID)
		}

		return errors.Join(err)
	}, failed)
}

// sendLive sends the output of a start that may still run, in the start's turn.
func (d *delivery) sendLive(
	ctx context.Context, sender workloads.Claim, start workloads.Folder,
	turn string, failed func(error),
) {
	if start.Gone || !start.Claimed {
		return
	}

	d.work.start(ctx, turn, func() error { return d.liveOutput(ctx, sender, start) }, failed)
}

// refused records a refusal, after which nothing about the start goes to the
// server anymore. It returns any other error.
func (d *delivery) refused(ctx context.Context, start workloads.Folder, err error) error {
	refusal, final := errors.AsType[workloads.RefusalError](err)
	if !final {
		return err
	}

	err = d.Folders.Answered(ctx, start, refusal.Answer)
	if err == nil {
		d.log.WarnContext(ctx, "the server takes nothing about a start, and its files stay",
			"start", start.StartID, "answer", refusal.Answer, "folder", start.Dir)
	}

	return errors.Join(err)
}
