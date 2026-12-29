// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

var errNoWorkers = errors.New("no lock, so no workers")

// WorkerService shows the workers. A server without the lock on its database has none,
// and its routes then never read or change the table.
type WorkerService interface {
	List(ctx context.Context) ([]workers.Worker, error)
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
