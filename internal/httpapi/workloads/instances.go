// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workloads"
)

// GetWorkloadInstance returns one instance of a workload.
func (h *Handler) GetWorkloadInstance(
	ctx context.Context, request GetWorkloadInstanceRequestObject,
) (GetWorkloadInstanceResponseObject, error) {
	workloadID, instanceID, err := instanceOf(request.Id, request.Instance)
	if err != nil {
		return nil, err
	}

	view, err := h.view(ctx, workloadID, instanceID)
	if err == nil && asked(request.Params.Attend) {
		h.workloads.Attend(instanceID)
	}

	return GetWorkloadInstance200JSONResponse(view), err
}

// StopWorkloadInstance stops one instance, and returns it as it is then.
func (h *Handler) StopWorkloadInstance(
	ctx context.Context, request StopWorkloadInstanceRequestObject,
) (StopWorkloadInstanceResponseObject, error) {
	workloadID, instanceID, err := instanceOf(request.Id, request.Instance)
	if err != nil {
		return nil, err
	}

	signal, grace, err := stopOf(request.Body)
	if err != nil {
		return nil, err
	}

	err = h.workloads.StopInstance(ctx, workloadID, instanceID, signal, grace)
	if err != nil {
		return nil, failure(err)
	}

	view, err := h.view(ctx, workloadID, instanceID)

	return StopWorkloadInstance200JSONResponse(view), err
}

// stopOf reads how a stop goes: TERM and then KILL after the default time,
// unless the body says otherwise.
func stopOf(body *api.WorkloadStopRequest) (workloads.Signal, time.Duration, error) {
	signal, grace := workloads.Terminate, workloads.DefaultTerminationGrace

	if body != nil && body.Signal != nil {
		if !body.Signal.Valid() {
			return "", 0, invalid()
		}

		signal = workloads.Signal(*body.Signal)
	}

	if body != nil && body.TerminationGrace != nil {
		parsed, err := time.ParseDuration(*body.TerminationGrace)
		if err != nil {
			return "", 0, invalid()
		}

		grace = parsed
	}

	return signal, grace, nil
}

// asked says whether an optional flag of a request is set.
func asked(flag *bool) bool { return flag != nil && *flag }
