// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The worker gets the input of an instance after its claim, keeps it until the
// virtual machine is gone, and boots only with all of it.

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// input gets the input of a claimed instance that can't boot without it.
func (d *delivery) input(ctx context.Context, sender workloads.Claim, instance workloads.Folder) {
	if !instance.Claimed || !instance.NeedsInput() || d.Instances == nil {
		return
	}

	sender.InstanceID, sender.Reservation = instance.InstanceID, instance.Reservation

	d.work.start(ctx, "input "+instance.Dir, func() error {
		err := d.fetch(ctx, sender, instance)
		if err != nil {
			return d.refused(ctx, instance, err)
		}

		return nil
	}, func(err error) {
		d.log.WarnContext(ctx, "input not fetched", "instance", instance.InstanceID, "error", err)
	})
}

// fetch stores the whole input of an instance, checked against the receipt. An input
// that can't be read whole ends the instance instead.
func (d *delivery) fetch(
	ctx context.Context, claim workloads.Claim, instance workloads.Folder,
) error {
	data, err := d.Instances.Input(ctx, claim)
	ref := instance.StdinContent

	switch {
	case err == nil && int64(len(data)) == ref.Size && domain.Digest(data) == ref.Digest:
		return d.Folders.Input(ctx, instance, data)
	case err == nil || errors.Is(err, workloads.ErrContentDamaged):
		return d.Folders.Cause(ctx, instance, workloads.Cause{
			Reason: workloads.InputReason, At: time.Now(), Grace: workloads.DefaultTerminationGrace,
		})
	default:
		return err
	}
}

// drop deletes the input of an instance that will never read it again.
func (d *delivery) drop(ctx context.Context, instance workloads.Folder) {
	if !instance.HasInput || !instance.Gone || instance.Waits() {
		return
	}

	d.work.start(ctx, "drop input "+instance.Dir,
		func() error { return d.Folders.DropInput(ctx, instance) },
		func(err error) {
			d.log.WarnContext(
				ctx,
				"input not deleted",
				"instance",
				instance.InstanceID,
				"error",
				err,
			)
		})
}
