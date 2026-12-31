// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi

import (
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

var errStopGrace = errors.New("invalid termination grace")

func wireReport(report workloads.Report) worker.WorkerReport {
	ready := worker.WorkerReportCondition{
		Type: worker.WorkerReportConditionTypeReady, Status: worker.WorkerReportConditionStatusTrue,
		Reason: report.NotReadyReason,
	}
	if ready.Reason != "" {
		ready.Status = worker.WorkerReportConditionStatusFalse
	}

	instances := make([]worker.WorkerReportInstance, 0, len(report.Instances))

	for _, instance := range report.Instances {
		instances = append(instances, worker.WorkerReportInstance{
			Id:          instance.ID,
			Reservation: int(instance.Reservation),
			Phase:       wirePhase(instance.Phase),
			StartedAt:   stamp(instance.StartedAt),
			Progress:    optionalInt(instance.Progress),
		})
	}

	return worker.WorkerReport{
		Id:       report.ID,
		Name:     report.Name,
		Version:  report.Version,
		Run:      int(report.Run),
		Sequence: report.Sequence,
		Labels: worker.WorkerReportLabels{
			Os: report.OS, Architecture: report.Architecture, Hypervisor: report.Hypervisor,
		},
		Capacity:    resources(report.Capacity),
		Allocatable: resources(report.Allocatable),
		WorkloadOverhead: worker.WorkerOverhead{
			Memory: bytesize.FormatBytes(report.OverheadMemoryBytes),
		},
		Conditions: []worker.WorkerReportCondition{ready},
		Instances:  &instances,
		Complete:   &report.Complete,
		Control:    optionalInt(report.Control),
	}
}

func resources(size workloads.WorkerResources) worker.WorkerResources {
	return worker.WorkerResources{
		Cpus: size.CPUs, Memory: bytesize.FormatBytes(size.MemoryBytes), Workloads: size.Workloads,
	}
}

func wirePhase(phase workloads.Phase) worker.WorkerReportInstancePhase {
	switch phase {
	case workloads.PhasePreparing:
		return worker.WorkerReportInstancePhasePreparing
	case workloads.PhaseStarting:
		return worker.WorkerReportInstancePhaseStarting
	case workloads.PhaseRunning:
		return worker.WorkerReportInstancePhaseRunning
	case workloads.PhaseEnding:
		return worker.WorkerReportInstancePhaseEnding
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

	answer.Replaced = reply.Control == nil && reply.Reservations == nil && reply.Stops == nil &&
		reply.Deletions == nil
	if reply.Control != nil {
		answer.Control = int64(*reply.Control)
	}

	answer.Reserved, answer.Deletions = readOffers(reply), readDeletions(reply)

	if reply.Stops != nil {
		var err error

		answer.Stops, err = readStops(*reply.Stops)
		if err != nil {
			return workloads.Answer{}, err
		}
	}

	return answer, nil
}

func readOffers(reply worker.WorkerReportAnswer) []workloads.Offer {
	if reply.Reservations == nil {
		return nil
	}

	var offers []workloads.Offer

	for _, offer := range *reply.Reservations {
		offers = append(offers, workloads.Offer{
			InstanceID: offer.Instance, Reservation: int64(offer.Reservation), Number: 0,
		})
	}

	return offers
}

func readDeletions(reply worker.WorkerReportAnswer) []workloads.Deletion {
	if reply.Deletions == nil {
		return nil
	}

	var deletions []workloads.Deletion

	for _, deletion := range *reply.Deletions {
		deletions = append(deletions, workloads.Deletion{
			WorkloadID: deletion.Workload, Number: int64(deletion.Number),
		})
	}

	return deletions
}

func readStops(stops []worker.WorkerStop) ([]workloads.Stop, error) {
	list := make([]workloads.Stop, 0, len(stops))

	for _, stop := range stops {
		grace, err := time.ParseDuration(stop.TerminationGrace)
		if err != nil || grace < 0 || grace > workloads.MaxTerminationGrace ||
			grace%time.Second != 0 {
			return nil, fmt.Errorf("%w for instance %s", errStopGrace, stop.Instance)
		}

		list = append(list, workloads.Stop{
			InstanceID: stop.Instance, Reservation: int64(stop.Reservation), Number: 0,
			Reason: stop.Reason, Grace: grace, Unknown: stop.Unknown,
		})
	}

	return list, nil
}
