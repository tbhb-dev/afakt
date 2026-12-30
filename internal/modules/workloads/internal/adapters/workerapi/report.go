// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi

import (
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

func wireReport(report workloads.Report) worker.WorkerReport {
	ready := worker.WorkerReportCondition{
		Type: worker.WorkerReportConditionTypeReady, Status: worker.WorkerReportConditionStatusTrue,
		Reason: report.NotReadyReason,
	}
	if ready.Reason != "" {
		ready.Status = worker.WorkerReportConditionStatusFalse
	}

	starts := make([]worker.WorkerReportStart, 0, len(report.Starts))

	for _, start := range report.Starts {
		starts = append(starts, worker.WorkerReportStart{
			Id: start.ID, Reservation: int(start.Reservation), Phase: wirePhase(start.Phase),
			StartedAt: stamp(start.StartedAt), Progress: optionalInt(start.Progress),
		})
	}

	return worker.WorkerReport{
		Id: report.ID, Name: report.Name, Version: report.Version,
		Run: int(report.Run), Sequence: report.Sequence,
		Labels: worker.WorkerReportLabels{
			Os: report.OS, Architecture: report.Architecture, Hypervisor: report.Hypervisor,
		},
		Capacity: resources(report.Capacity), Allocatable: resources(report.Allocatable),
		WorkloadOverhead: worker.WorkerOverhead{Memory: bytesize.FormatBytes(report.OverheadMemoryBytes)},
		Conditions:       []worker.WorkerReportCondition{ready},
		Starts:           &starts, Complete: &report.Complete, Control: optionalInt(report.Control),
	}
}

func resources(size workloads.WorkerResources) worker.WorkerResources {
	return worker.WorkerResources{
		Cpus: size.CPUs, Memory: bytesize.FormatBytes(size.MemoryBytes), Workloads: size.Workloads,
	}
}

func wirePhase(phase workloads.Phase) worker.WorkerReportStartPhase {
	switch phase {
	case workloads.PhasePreparing:
		return worker.WorkerReportStartPhasePreparing
	case workloads.PhaseStarting:
		return worker.WorkerReportStartPhaseStarting
	case workloads.PhaseRunning:
		return worker.WorkerReportStartPhaseRunning
	case workloads.PhaseEnding:
		return worker.WorkerReportStartPhaseEnding
	default:
		return ""
	}
}

func optionalInt(value *int64) *int {
	if value == nil {
		return nil
	}

	return new(int(*value))
}

func stamp(at time.Time) *string {
	if at.IsZero() {
		return nil
	}

	return new(at.UTC().Format(time.RFC3339Nano))
}

func readReport(reply worker.WorkerReportAnswer) (workloads.Answer, error) {
	var answer workloads.Answer

	if reply.Removed != nil && *reply.Removed {
		return answer, workloads.ErrRemoved
	}

	answer.Replaced = reply.Control == nil && reply.Reservations == nil && reply.Stops == nil
	if reply.Control != nil {
		answer.Control = int64(*reply.Control)
	}

	if reply.Reservations != nil {
		for _, offer := range *reply.Reservations {
			answer.Reserved = append(answer.Reserved, workloads.Offer{
				StartID: offer.Start, Reservation: int64(offer.Reservation), Number: 0,
			})
		}
	}

	if reply.Stops != nil {
		for _, stop := range *reply.Stops {
			grace, err := time.ParseDuration(stop.TerminationGrace)
			if err != nil || grace < 0 || grace > workloads.MaxTerminationGrace || grace%time.Second != 0 {
				return workloads.Answer{}, fmt.Errorf("invalid termination grace for start %s", stop.Start)
			}

			answer.Stops = append(answer.Stops, workloads.Stop{
				StartID: stop.Start, Reservation: int64(stop.Reservation), Number: 0,
				Reason: stop.Reason, Grace: grace, Unknown: stop.Unknown,
			})
		}
	}

	return answer, nil
}
