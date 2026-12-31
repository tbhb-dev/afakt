// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The worker removes the files of the workloads that the server wants deleted, and
// of those that failed to start. It keeps nothing of a deletion itself: the server
// has it in each answer until the worker says what became of it.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errFilesStay = errors.New("files of a workload that failed to start are left")

// doom takes the deletions of an answer.
func (t *taken) doom(deletions []workloads.Deletion) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.doomed = slices.Clone(deletions)
}

// deletions returns those of the last answer that the server hasn't confirmed.
func (t *taken) deletions() []workloads.Deletion {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	return slices.Clone(t.doomed)
}

// deleted drops a deletion that the server has heard of.
func (t *taken) deleted(deletion workloads.Deletion) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.doomed = slices.DeleteFunc(t.doomed, func(other workloads.Deletion) bool {
		return other == deletion
	})
}

// deleteDoomed carries out each deletion whose workload has nothing left to do
// here: its virtual machine is proven gone, and the server has its end and output.
func (d *delivery) deleteDoomed(
	ctx context.Context, sender *workloads.Claim, found workloads.Folders,
) {
	// A preparation can make the folder of a workload.
	if sender == nil || d.Deletions == nil || d.work.running(prepareKey) {
		return
	}

	for _, deletion := range d.taken.deletions() {
		busy := slices.ContainsFunc(found.Instances, func(instance workloads.Folder) bool {
			return instance.WorkloadID == deletion.WorkloadID && !d.done(instance)
		})
		if !busy {
			d.delete(ctx, *sender, deletion)
		}
	}
}

// done says whether nothing about an instance is left to do: no work on its folder
// runs, its virtual machine is proven gone, and the server has had its last word.
// Only an intent whose claim the server never answered needs no word.
func (d *delivery) done(instance workloads.Folder) bool {
	for _, work := range []string{"claim ", "boot ", "output and end "} {
		if d.work.running(work + instance.Dir) {
			return false
		}
	}

	return instance.Gone && (instance.Unclaimed || instance.Answer != "")
}

func (d *delivery) delete(
	ctx context.Context, sender workloads.Claim, deletion workloads.Deletion,
) {
	d.work.start(ctx, deleteKey(deletion.WorkloadID), func() error {
		left, err := d.Folders.Delete(ctx, deletion.WorkloadID)
		if err != nil {
			return errors.Join(err)
		}

		if left != nil {
			d.log.WarnContext(ctx, "workload files not deleted",
				"workload", deletion.WorkloadID, "folder", left.Path, "reason", left.Reason)
		}

		err = d.Deletions.ConfirmDeletion(ctx, workloads.DeletionReport{
			WorkerID: sender.WorkerID, Run: sender.Run, WorkloadID: deletion.WorkloadID,
			Number: deletion.Number, Left: left,
		})
		if err != nil {
			return errors.Join(err)
		}

		d.taken.deleted(deletion)

		return nil
	}, func(err error) {
		d.log.WarnContext(ctx, "workload not deleted yet",
			"workload", deletion.WorkloadID, "error", err)
	})
}

// discard removes the files of a workload that failed to start, once the server
// has taken its end. Nobody's work can be in them, and the log of the failed boot
// stays.
func (d *delivery) discard(ctx context.Context, instance workloads.Folder) {
	if !instance.Gone || instance.Answer != domain.EndedAnswer || !instance.FailedToStart() {
		return
	}

	d.work.start(ctx, deleteKey(instance.WorkloadID), func() error {
		left, err := d.Folders.Delete(ctx, instance.WorkloadID)
		if err == nil && left != nil {
			err = fmt.Errorf("%w: %s: %s", errFilesStay, left.Path, left.Reason)
		}

		return errors.Join(err)
	}, func(err error) {
		d.log.WarnContext(ctx, "workload files not deleted",
			"workload", instance.WorkloadID, "error", err)
	})
}

// deleteKey keeps two removals of one workload's files apart.
func deleteKey(workloadID string) string { return "delete " + workloadID }
