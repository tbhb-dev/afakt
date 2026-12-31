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
func (r Reporter) identify(identity *Identity) {
	var self workloads.Claim

	self.WorkerID, self.Run = identity.ID, identity.Run
	r.self.Store(&self)
}

// worker returns who this worker is, or nobody before it has its identity.
func (r Reporter) worker() workloads.Claim {
	var self workloads.Claim

	if r.self != nil {
		if known := r.self.Load(); known != nil {
			self = *known
		}
	}

	return self
}

// adoptAll takes over each supervisor that runs, before the first report. One
// that doesn't answer yet, the work on the folders takes over later.
func (r Reporter) adoptAll(ctx context.Context, log *slog.Logger) {
	for _, instance := range r.Folders.Scan(ctx).Instances {
		if !supervised(instance) {
			continue
		}

		err := r.adoptOne(ctx, log, instance)
		// ast-grep-ignore: fault-handling-002 -- The work on the folders tries again.
		if err != nil {
			log.WarnContext(ctx, "supervisor not adopted yet",
				"instance", instance.InstanceID, "error", err)
		}
	}
}

// supervised says whether a supervisor may run for the instance.
func supervised(instance workloads.Folder) bool { return instance.Held && instance.Claimed }

func (r Reporter) adoptOne(ctx context.Context, log *slog.Logger, instance workloads.Folder) error {
	worker := r.worker()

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
	if !supervised(instance) || d.work.running("boot "+instance.Dir) ||
		d.adopted.has(listens(instance, d.worker())) {
		return
	}

	d.work.start(ctx, "adopt "+instance.Dir, func() error {
		return d.adoptOne(ctx, d.log, instance)
	}, func(err error) {
		d.log.WarnContext(ctx, "supervisor not adopted",
			"instance", instance.InstanceID, "error", err)
	})
}
