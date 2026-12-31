// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"

	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// TerminateWorkload asks for a workload to be deleted, and returns it as it is then.
func (h *Handler) TerminateWorkload(
	ctx context.Context, request TerminateWorkloadRequestObject,
) (TerminateWorkloadResponseObject, error) {
	id, err := typeid.Parse("workload", request.Id)
	if err != nil {
		return nil, invalid()
	}

	err = h.workloads.DeleteWorkload(ctx, id)
	if err != nil {
		return nil, failure(err)
	}

	record, err := h.workloads.GetWorkload(ctx, id)
	if err != nil {
		return nil, failure(err)
	}

	view, err := workloadView(record)

	return TerminateWorkload200JSONResponse(view), err
}
