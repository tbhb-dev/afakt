// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

var (
	errNoWorkers   = errors.New("no lock, so no workers")
	errNoWorkerTag = errors.New("no If-Match for a worker")
)

// WorkerService shows the workers. A server without the lock on its database has none,
// and its routes then never read or change the table.
type WorkerService interface {
	List(ctx context.Context) ([]workers.Worker, error)
	// Get takes a name or an ID, and fails with worker.ErrNotFound.
	Get(ctx context.Context, ref string) (workers.Worker, error)
	// Remove fails with worker.ErrStale unless the worker still has this ID and revision,
	// and with a [worker.HasWorkloadsError] without force while it has workloads.
	Remove(ctx context.Context, ref, id string, revision uint64, force bool) (worker.Removal, error)
}

// RegisterWorkers adds the routes of workers, for the same callers as RegisterSecrets.
// service is nil on a server without the lock on its database.
func RegisterWorkers(mux *http.ServeMux, log *slog.Logger, service WorkerService, uid int) {
	routes := secretRoutes(mux, log, uid)
	handle := func(pattern string, answer secretHandler) {
		if service == nil {
			answer = withoutWorkers
		}

		routes(pattern, answer)
	}

	handle("GET /api/v1/workers", listWorkers(service))
	handle("GET /api/v1/workers/{ref}", viewWorker(service))
	handle("DELETE /api/v1/workers/{ref}", removeWorker(service))
}

func withoutWorkers(http.ResponseWriter, *http.Request) (int, any, error) {
	return 0, nil, errNoWorkers
}

func listWorkers(service WorkerService) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		found, err := service.List(request.Context())

		body := serverv1.WorkerList{Workers: make([]serverv1.Worker, 0, len(found))}
		for _, one := range found {
			body.Workers = append(body.Workers, workerBody(one))
		}

		return http.StatusOK, body, err
	}
}

// viewWorker returns one worker with the tag that a change to it needs. A report of the
// worker leaves the tag as it is.
func viewWorker(service WorkerService) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		found, err := service.Get(request.Context(), request.PathValue("ref"))
		if err != nil {
			return 0, nil, err
		}

		writer.Header().Set("ETag", entityTag(found.ID, found.Revision))

		body := workerBody(found)
		body.Workloads = new(heldBody(found.Held))

		return http.StatusOK, body, nil
	}
}

// removeWorker removes the worker that the caller last saw, which If-Match names. With
// force, the server marks its workloads as lost.
func removeWorker(service WorkerService) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		tags := request.Header.Values(tagField)
		if len(tags) == 0 {
			return 0, nil, errNoWorkerTag
		}

		given := strings.Join(tags, ", ") // parseEntityTag refuses a list.

		identifier, revision, err := parseEntityTag("worker", given)
		if err != nil {
			return 0, nil, err
		}

		// Anything else could be a mistyped dry run, as in readBody.
		if query := request.URL.RawQuery; query != "" && query != "force=true" {
			return 0, nil, errInvalidRequest
		}

		removed, err := service.Remove(request.Context(), request.PathValue("ref"), identifier,
			revision, request.URL.RawQuery != "")
		if err != nil {
			return 0, nil, err
		}

		return http.StatusOK, serverv1.WorkerRemoval{
			Id: removed.ID, Name: removed.Name, Workloads: heldBody(removed.Lost),
		}, nil
	}
}

// heldBody lists the workloads that the server has on a worker.
func heldBody(held worker.Held) serverv1.WorkerWorkloads {
	items := make([]serverv1.WorkerWorkload, 0, len(held.Workloads))
	for _, one := range held.Workloads {
		items = append(items, serverv1.WorkerWorkload{
			Id: one.ID, Name: optional(one.Name), State: serverv1.WorkerWorkloadState(one.State),
		})
	}

	return serverv1.WorkerWorkloads{Total: held.Total, Items: items}
}

// workerBody turns a worker into the answer of every route that shows one.
func workerBody(one workers.Worker) serverv1.Worker {
	size := func(resources worker.Resources) serverv1.WorkerResources {
		return serverv1.WorkerResources{
			Cpus: resources.CPUs, Memory: worker.FormatBytes(resources.MemoryBytes),
			Workloads: resources.Workloads,
		}
	}

	ready := serverv1.WorkerCondition{
		Type:   serverv1.WorkerConditionTypeReady,
		Status: serverv1.WorkerConditionStatus(one.Ready.Status), Reason: nil,
	}
	if one.Ready.Reason != "" {
		ready.Reason = &one.Ready.Reason
	}

	return serverv1.Worker{
		Id: one.ID, Name: one.Name, Labels: one.Labels(),
		Spec: serverv1.WorkerSpec{Unschedulable: one.Unschedulable},
		Status: serverv1.WorkerStatus{
			Capacity: size(one.Capacity), Allocatable: size(one.Allocatable),
			WorkloadOverhead: serverv1.WorkerOverhead{
				Memory: worker.FormatBytes(one.OverheadMemoryBytes),
			},
			Conditions: []serverv1.WorkerCondition{ready},
			Version:    one.Version,
			ReportedAt: one.ReportedAt.UTC().Format(time.RFC3339),
		},
	}
}
