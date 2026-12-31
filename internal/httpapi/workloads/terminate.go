// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	api "go.tbhb.dev/afakt/sdk/go/workloads"
)

// TerminateWorkload asks for a workload to be deleted, and returns it as it is then.
func (h *Handler) TerminateWorkload(
	ctx context.Context, request TerminateWorkloadRequestObject,
) (TerminateWorkloadResponseObject, error) {
	workloadID, err := typeid.Parse("workload", request.Id)
	if err != nil {
		return nil, invalid()
	}

	err = h.workloads.DeleteWorkload(ctx, workloadID)
	if err != nil {
		return nil, failure(err)
	}

	record, err := h.workloads.GetWorkload(ctx, workloadID)
	if err != nil {
		return nil, failure(err)
	}

	view, err := workloadView(record)

	return TerminateWorkload200JSONResponse(view), err
}

// showDeletion adds to view what it says about the workload's deletion.
func showDeletion(view *api.Workload, job workloads.JobSpec, record workloads.WorkloadRecord) {
	if job.DeleteWhenEnded {
		view.Spec.DeleteWhenEnded = new(true)
	}

	if worker := record.AbandonedBy(); worker != "" {
		view.UnconfirmedWorkerID = &worker
	}

	if record.State == workloads.WorkloadTerminating && record.FilesLeft.Path != "" {
		view.FilesLeft = &api.WorkloadFilesLeft{
			Path: record.FilesLeft.Path, Reason: record.FilesLeft.Reason,
		}
	}
}
