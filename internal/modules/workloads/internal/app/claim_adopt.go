// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// A worker that has started again takes over the supervisors that run, from the
// folders of their workloads.

import (
	"context"
	"errors"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// adoptAll takes over each supervisor that runs. One that doesn't answer yet, the
// work on the folders takes over later.
func (r Reporter) adoptAll(ctx context.Context, log *slog.Logger) {
	for _, instance := range r.Folders.Scan(ctx).Instances {
		if r.toAdopt(instance) {
			// The work on the folders tries what fails here again, and logs it then.
			_ = r.adoptOne(ctx, log, instance)
		}
	}
}

// toAdopt says whether a supervisor may run for the instance that hasn't heard of
// this run.
func (r Reporter) toAdopt(instance workloads.Folder) bool {
	return instance.Held && instance.Claimed && !r.adopted.has(instance.Dir)
}

func (r Reporter) adoptOne(
	ctx context.Context, log *slog.Logger, instance workloads.Folder,
) error {
	err := r.Folders.Adopt(ctx, instance, r.run)
	if err == nil {
		r.adopted.add(instance.Dir)
		log.InfoContext(ctx, "supervisor adopted", "instance", instance.InstanceID)
	}

	return err
}

// adopt takes over the supervisor of an instance, once. A boot of this run has a
// supervisor that knows the run already.
func (d *delivery) adopt(ctx context.Context, instance workloads.Folder) {
	if !d.toAdopt(instance) || d.work.running("boot "+instance.Dir) {
		return
	}

	d.work.start(ctx, "adopt "+instance.Dir, func() error {
		return d.adoptOne(ctx, d.log, instance)
	}, func(err error) {
		if d.turnedAway(ctx, instance, err) {
			return
		}

		d.log.WarnContext(ctx, "supervisor not adopted",
			"instance", instance.InstanceID, "error", err)
	})
}

// turnedAway says whether err is a supervisor's refusal of this run of the worker,
// and logs the first one about an instance. A lost worker.json starts the numbers
// of the runs again, and then no stop reaches a workload that has heard a higher one.
func (d *delivery) turnedAway(ctx context.Context, instance workloads.Folder, err error) bool {
	refused := errors.Is(err, workloads.ErrRunSuperseded)
	if refused && d.turned.add(instance.InstanceID) {
		d.log.WarnContext(ctx, "a supervisor refuses this worker's stops, because it "+
			"has heard a later run of the worker, as after a loss of worker.json",
			"workload", instance.WorkloadID, "instance", instance.InstanceID, "run", d.run)
	}

	return refused
}
