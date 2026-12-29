// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const reportsPath = "/v1/worker-reports"

// Report sends one report of a named worker on link.sock. The worker is ready
// unless the report has a reason. It fails with worker.ErrRemoved if somebody removed
// the worker.
func (c *Client) Report(ctx context.Context, report worker.Report) error {
	const limit = 20 * time.Second

	ready := serverv1.WorkerReportCondition{
		Type:   serverv1.WorkerReportConditionTypeReady,
		Status: serverv1.WorkerReportConditionStatusTrue, Reason: report.NotReadyReason,
	}
	if ready.Reason != "" {
		ready.Status = serverv1.WorkerReportConditionStatusFalse
	}

	body, err := json.Marshal(serverv1.WorkerReport{
		Id: report.ID, Name: report.Name, Version: report.Version,
		Run: report.Run, Sequence: report.Sequence,
		Labels: serverv1.WorkerReportLabels{
			Os: report.OS, Architecture: report.Architecture, Hypervisor: report.Hypervisor,
		},
		Capacity: resources(report.Capacity), Allocatable: resources(report.Allocatable),
		WorkloadOverhead: serverv1.WorkerOverhead{
			Memory: worker.FormatBytes(report.OverheadMemoryBytes),
		},
		Conditions: []serverv1.WorkerReportCondition{ready},
		// The worker has no starts to list yet.
		Starts: nil, Complete: nil, Control: nil,
	})
	if err != nil {
		return errors.Join(err)
	}

	ask := call{http.MethodPost, reportsPath, body, limit, maxAnswer, true}

	var answer serverv1.WorkerReportAnswer

	err = c.do(ctx, ask, &answer)
	if err == nil && answer.Removed != nil && *answer.Removed {
		return worker.ErrRemoved
	}

	return err
}

// resources puts a size of the worker into its form on the wire.
func resources(size worker.Resources) serverv1.WorkerResources {
	return serverv1.WorkerResources{
		Cpus: size.CPUs, Memory: worker.FormatBytes(size.MemoryBytes), Workloads: size.Workloads,
	}
}
