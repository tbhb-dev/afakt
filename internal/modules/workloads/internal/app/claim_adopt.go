// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// A worker that has started again takes over the supervisors that run, from the
// folders of their workloads.

import (
	"context"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// identify notes who this worker is from here on.
func (r Reporter) identify(workerID string, run int64) {
	var self workloads.Claim

	self.WorkerID, self.Run = workerID, run
	r.self.Store(&self)
}

// worker returns who this worker is, or nobody before it has a server's ID.
func (r Reporter) worker() workloads.Claim {
	var self workloads.Claim

	if r.self != nil {
		if known := r.self.Load(); known != nil {
			self = *known
		}
	}

	return self
}

// adoptAll takes over each supervisor that runs, before the server hears of this run.
// One that doesn't answer yet, the work on the folders takes over later.
func (r Reporter) adoptAll(ctx context.Context, log *slog.Logger, workerID string, run int64) {
	var worker workloads.Claim

	worker.WorkerID, worker.Run = workerID, run

	for _, instance := range r.Folders.Scan(ctx).Instances {
		if r.toAdopt(instance, worker) {
			// The work on the folders tries what fails here again, and logs it then.
			_ = r.adoptOne(ctx, log, instance, worker)
		}
	}
}

// toAdopt says whether a supervisor may run for the instance that hasn't heard of the
// worker's run.
func (r Reporter) toAdopt(instance workloads.Folder, worker workloads.Claim) bool {
	return instance.Held && instance.Claimed && !r.adopted.has(listens(instance, worker))
}

func (r Reporter) adoptOne(
	ctx context.Context, log *slog.Logger, instance workloads.Folder, worker workloads.Claim,
) error {
	err := r.Folders.Adopt(ctx, instance, worker)
	if err == nil {
		r.adopted.add(listens(instance, worker))
		log.InfoContext(ctx, "supervisor adopted", "instance", instance.InstanceID)
	}

	return err
}

// listens is the mark of a supervisor that listens to the worker.
func listens(instance workloads.Folder, worker workloads.Claim) string {
	return instance.Dir + " " + worker.WorkerID
}

// adopt takes over the supervisor of an instance, once. A boot of this run has a
// supervisor that knows the run already.
func (d *delivery) adopt(ctx context.Context, instance workloads.Folder) {
	worker := d.worker()
	if worker.WorkerID == "" || !d.toAdopt(instance, worker) ||
		d.work.running("boot "+instance.Dir) {
		return
	}

	d.work.start(ctx, "adopt "+instance.Dir, func() error {
		return d.adoptOne(ctx, d.log, instance, worker)
	}, func(err error) {
		d.log.WarnContext(ctx, "supervisor not adopted",
			"instance", instance.InstanceID, "error", err)
	})
}
