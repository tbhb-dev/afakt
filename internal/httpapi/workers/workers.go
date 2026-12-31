// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	sdk "go.tbhb.dev/afakt/sdk/go/workers"
	workloadsapi "go.tbhb.dev/afakt/sdk/go/workloads"
)

// ListWorkers returns the workers by name.
func (h *Handler) ListWorkers(
	ctx context.Context, _ ListWorkersRequestObject,
) (ListWorkersResponseObject, error) {
	found, err := h.deps.Workers.List(ctx)
	if err != nil {
		return nil, err
	}

	list := sdk.WorkerList{Workers: make([]sdk.Worker, 0, len(found))}
	for _, one := range found {
		list.Workers = append(list.Workers, body(one))
	}

	return ListWorkers200JSONResponse(list), nil
}

// GetWorker returns one worker with the tag that a change to it needs. A report of the
// worker leaves the tag as it is.
func (h *Handler) GetWorker(
	ctx context.Context, request GetWorkerRequestObject,
) (GetWorkerResponseObject, error) {
	found, err := h.deps.Workers.Get(ctx, request.Ref)
	if err != nil {
		return nil, err
	}

	// Only the view of one worker lists what the server has on it.
	shown := body(found)
	shown.Workloads = new(held(found.Held))

	return GetWorker200JSONResponse{
		Body:    shown,
		Headers: GetWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

// UpdateWorker changes the labels that people set, with a JSON Patch.
func (h *Handler) UpdateWorker(
	ctx context.Context, request UpdateWorkerRequestObject,
) (UpdateWorkerResponseObject, error) {
	identifier, revision, err := parseTag(request.Params.IfMatch)
	if err != nil {
		return nil, err
	}

	changes, err := labelChanges(*request.Body)
	if err != nil {
		return nil, err
	}

	found, err := h.deps.Workers.Label(ctx, request.Ref, identifier, revision, changes)
	if err != nil {
		return nil, err
	}

	return UpdateWorker200JSONResponse{
		Body:    body(found),
		Headers: UpdateWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

// RemoveWorker removes the worker that the caller last saw, which If-Match names. With
// force, the server marks its workloads as lost.
func (h *Handler) RemoveWorker(
	ctx context.Context, request RemoveWorkerRequestObject,
) (RemoveWorkerResponseObject, error) {
	identifier, revision, err := parseTag(request.Params.IfMatch)
	if err != nil {
		return nil, err
	}

	force := request.Params.Force != nil && *request.Params.Force

	removed, err := h.deps.Workers.Remove(ctx, request.Ref, identifier, revision, force)
	if refusal, has := errors.AsType[*workloads.HasWorkloadsError](err); has {
		return stillHas(refusal.Held), nil
	}

	if err != nil {
		return nil, err
	}

	return RemoveWorker200JSONResponse{
		Id: removed.ID, Name: removed.Name, Workloads: held(removed.Lost),
	}, nil
}

// CordonWorker closes the worker that If-Match names to new workloads.
func (h *Handler) CordonWorker(
	ctx context.Context, request CordonWorkerRequestObject,
) (CordonWorkerResponseObject, error) {
	found, err := h.cordon(ctx, request.Ref, request.Params.IfMatch, true)
	if err != nil {
		return nil, err
	}

	return CordonWorker200JSONResponse{
		Body:    body(found),
		Headers: CordonWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

// UncordonWorker opens the worker that If-Match names to new workloads.
func (h *Handler) UncordonWorker(
	ctx context.Context, request UncordonWorkerRequestObject,
) (UncordonWorkerResponseObject, error) {
	found, err := h.cordon(ctx, request.Ref, request.Params.IfMatch, false)
	if err != nil {
		return nil, err
	}

	return UncordonWorker200JSONResponse{
		Body:    body(found),
		Headers: UncordonWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

func (h *Handler) cordon(
	ctx context.Context, ref, tag string, unschedulable bool,
) (workloads.Worker, error) {
	identifier, revision, err := parseTag(tag)
	if err != nil {
		return workloads.Worker{}, err
	}

	return h.deps.Workers.Cordon(ctx, ref, identifier, revision, unschedulable)
}

// stillHas is the problem of a removal that the server refused, which names the
// workloads and how many there are.
func stillHas(found workloads.Held) RemoveWorker409ApplicationProblemPlusJSONResponse {
	trace := [16]byte{}
	rand.Read(trace[:])

	return RemoveWorker409ApplicationProblemPlusJSONResponse{
		Title: http.StatusText(http.StatusConflict), Status: http.StatusConflict,
		Code: hasWorkloadsCode, Detail: hasWorkloadsDetail,
		TraceID: hex.EncodeToString(trace[:]), Workloads: held(found),
	}
}

// held lists the workloads that the server has on a worker.
func held(found workloads.Held) sdk.WorkerWorkloads {
	items := make([]sdk.WorkerWorkload, 0, len(found.Workloads))

	for _, one := range found.Workloads {
		item := sdk.WorkerWorkload{
			Id: one.ID, Name: nil,
			Status: workloadsapi.WorkloadStatus{
				Phase: workloadsapi.WorkloadStatusPhase(
					apiroute.Code(string(one.Phase)),
				),
				Reason: nil,
			},
		}
		if one.Name != "" {
			item.Name = &one.Name
		}

		items = append(items, item)
	}

	return sdk.WorkerWorkloads{Total: found.Total, Items: items}
}

// body turns a worker into the answer of every route that shows one.
func body(one workloads.Worker) sdk.Worker {
	size := func(resources workloads.WorkerResources) sdk.WorkerResources {
		return sdk.WorkerResources{
			Cpus: resources.CPUs, Memory: bytesize.FormatBytes(resources.MemoryBytes),
			Workloads: resources.Workloads,
		}
	}

	ready := sdk.WorkerCondition{
		Type:   sdk.WorkerConditionTypeReady,
		Status: sdk.WorkerConditionStatus(apiroute.Code(one.Ready.Status)), Reason: nil,
	}
	if one.Ready.Reason != "" {
		ready.Reason = &one.Ready.Reason
	}

	return sdk.Worker{
		Id: one.ID, Name: one.Name, Labels: one.Labels(),
		Spec: sdk.WorkerSpec{Unschedulable: one.Unschedulable},
		Status: sdk.WorkerStatus{
			Capacity: size(one.Capacity), Allocatable: size(one.Allocatable),
			WorkloadOverhead: sdk.WorkerOverhead{
				Memory: bytesize.FormatBytes(one.OverheadMemoryBytes),
			},
			Conditions: []sdk.WorkerCondition{ready},
			Version:    one.Version,
			ReportedAt: one.ReportedAt.UTC().Format(time.RFC3339),
		},
		Workloads: nil, // Only the view of one worker has it.
	}
}
