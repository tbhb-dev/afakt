// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const reportsPath = "/v1/worker-reports"

// Report sends one report of a named worker on link.sock. The worker is ready
// unless the report has a reason. The answer has the control number to repeat,
// and every start to stop. It fails with worker.ErrRemoved if somebody removed the worker.
func (c *Client) Report(ctx context.Context, report worker.Report) (worker.Answer, error) {
	var got worker.Answer

	const limit = 20 * time.Second

	ready := serverv1.WorkerReportCondition{
		Type:   serverv1.WorkerReportConditionTypeReady,
		Status: serverv1.WorkerReportConditionStatusTrue, Reason: report.NotReadyReason,
	}
	if ready.Reason != "" {
		ready.Status = serverv1.WorkerReportConditionStatusFalse
	}

	body, err := json.Marshal(serverv1.WorkerReport{
		Id:       report.ID,
		Name:     report.Name,
		Version:  report.Version,
		Run:      report.Run,
		Sequence: report.Sequence,
		Labels: serverv1.WorkerReportLabels{
			Os: report.OS, Architecture: report.Architecture, Hypervisor: report.Hypervisor,
		},
		Capacity:    resources(report.Capacity),
		Allocatable: resources(report.Allocatable),
		WorkloadOverhead: serverv1.WorkerOverhead{
			Memory: worker.FormatBytes(report.OverheadMemoryBytes),
		},
		Conditions: []serverv1.WorkerReportCondition{ready},
		Starts: starts(
			report.Starts,
		),
		Complete: &report.Complete,
		Control:  optional(report.Control),
	})
	if err != nil {
		return got, errors.Join(err)
	}

	ask := call{http.MethodPost, reportsPath, body, limit, maxAnswer, true}

	var answer serverv1.WorkerReportAnswer

	err = c.do(ctx, ask, &answer)
	if err == nil && answer.Removed != nil && *answer.Removed {
		return got, worker.ErrRemoved
	}

	if answer.Control != nil {
		got.Control = int64(*answer.Control)
	}

	if err == nil {
		got.Reserved = offers(answer.Reservations)
		got.Stops, err = stops(answer.Stops)
	}

	return got, err
}

// offers reads the reservations of an answer.
func offers(wire *[]serverv1.WorkerReservation) []worker.Offer {
	if wire == nil {
		return nil
	}

	list := make([]worker.Offer, 0, len(*wire))
	for _, offer := range *wire {
		list = append(list, worker.Offer{
			StartID: offer.Start, Reservation: uint64(max(offer.Reservation, 0)),
		})
	}

	return list
}

// stops reads the stops of an answer. The schema bounds each grace period.
func stops(wire *[]serverv1.WorkerStop) ([]worker.Stop, error) {
	if wire == nil {
		return nil, nil
	}

	list := make([]worker.Stop, 0, len(*wire))

	for _, entry := range *wire {
		grace, err := time.ParseDuration(entry.TerminationGrace)
		if err != nil {
			return nil, fmt.Errorf("read the grace period of a stop: %w", err)
		}

		list = append(list, worker.Stop{
			StartID: entry.Start, Reservation: uint64(max(entry.Reservation, 0)), Number: 0,
			Reason: entry.Reason, Grace: grace, Unknown: entry.Unknown,
		})
	}

	return list, nil
}

// starts puts the entries of a report into their form on the wire.
func starts(entries []worker.StartReport) *[]serverv1.WorkerReportStart {
	wire := make([]serverv1.WorkerReportStart, 0, len(entries))

	for _, entry := range entries {
		wire = append(wire, serverv1.WorkerReportStart{
			Id: entry.ID, Reservation: int(min(entry.Reservation, math.MaxInt64)),
			Phase:    serverv1.WorkerReportStartPhase(entry.Phase),
			Progress: optional(entry.Progress), StartedAt: stamp(entry.StartedAt),
		})
	}

	return &wire
}

// optional puts an optional number into its form on the wire.
func optional(value *int64) *int {
	if value == nil {
		return nil
	}

	return new(int(*value))
}

// stamp writes a time in RFC 3339, and leaves a missing one out.
func stamp(at time.Time) *string {
	if at.IsZero() {
		return nil
	}

	return new(at.UTC().Format(time.RFC3339Nano))
}

// resources puts a size of the worker into its form on the wire.
func resources(size worker.Resources) serverv1.WorkerResources {
	return serverv1.WorkerResources{
		Cpus: size.CPUs, Memory: worker.FormatBytes(size.MemoryBytes), Workloads: size.Workloads,
	}
}
