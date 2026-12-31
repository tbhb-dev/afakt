// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The worker gets the input of a start after its claim, keeps it until the
// virtual machine is gone, and boots only with all of it.

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// input gets the input of a claimed start that can't boot without it.
func (d *delivery) input(ctx context.Context, sender workloads.Claim, start workloads.Folder) {
	if !start.Claimed || !start.NeedsInput() || d.Starts == nil {
		return
	}

	sender.StartID, sender.Reservation = start.StartID, start.Reservation

	d.work.start(ctx, "input "+start.Dir, func() error {
		err := d.fetch(ctx, sender, start)
		if err != nil {
			return d.refused(ctx, start, err)
		}

		return nil
	}, func(err error) {
		d.log.WarnContext(ctx, "input not fetched", "start", start.StartID, "error", err)
	})
}

// fetch stores the whole input of a start, checked against the receipt. An input
// that can't be read whole ends the start instead.
func (d *delivery) fetch(
	ctx context.Context, claim workloads.Claim, start workloads.Folder,
) error {
	data, err := d.Starts.Input(ctx, claim)
	ref := start.StdinContent

	switch {
	case err == nil && int64(len(data)) == ref.Size && domain.Digest(data) == ref.Digest:
		return d.Folders.Input(ctx, start, data)
	case err == nil || errors.Is(err, workloads.ErrContentDamaged):
		return d.Folders.Cause(ctx, start, workloads.Cause{
			Reason: workloads.InputReason, At: time.Now(), Grace: workloads.DefaultTerminationGrace,
		})
	default:
		return err
	}
}

// drop deletes the input of a start that will never read it again.
func (d *delivery) drop(ctx context.Context, start workloads.Folder) {
	if !start.HasInput || !start.Gone || start.Waits() {
		return
	}

	d.work.start(ctx, "drop input "+start.Dir,
		func() error { return d.Folders.DropInput(ctx, start) },
		func(err error) {
			d.log.WarnContext(ctx, "input not deleted", "start", start.StartID, "error", err)
		})
}
