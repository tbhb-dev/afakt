// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var errStoredImage = errors.New("the stored workload has no readable main container image")

// WorkloadLister reads a project's workloads from the server's store.
type WorkloadLister interface {
	ListWorkloadRecords(
		ctx context.Context,
		project, after string,
		limit int,
	) ([]workloads.WorkloadRecord, int, error)
}

// ListWorkloads returns one page without the commands and credential references in each spec.
func ListWorkloads(
	ctx context.Context, store WorkloadLister, project, after string, limit int,
) (workloads.WorkloadPage, error) {
	if limit < 1 || limit > workloads.MaxWorkloadListLimit {
		return workloads.WorkloadPage{}, workloads.ErrInvalidWorkloadPage
	}

	if !validWorkloadCursor(after) {
		return workloads.WorkloadPage{}, workloads.ErrInvalidWorkloadPage
	}

	records, total, err := store.ListWorkloadRecords(ctx, project, after, limit+1)
	if err != nil {
		return workloads.WorkloadPage{}, fmt.Errorf("list workload records: %w", err)
	}

	selected := make([]workloads.WorkloadSummary, 0, min(len(records), limit))
	page := workloads.WorkloadPage{Workloads: selected, Total: total, NextAfter: ""}

	if len(records) > limit {
		page.NextAfter = records[limit-1].ID
		records = records[:limit]
	}

	for _, record := range records {
		summary, err := summarizeWorkload(record)
		if err != nil {
			return workloads.WorkloadPage{}, err
		}

		page.Workloads = append(page.Workloads, summary)
	}

	return page, nil
}

func validWorkloadCursor(after string) bool {
	if after == "" {
		return true
	}

	id, err := typeid.Parse("workload", after)

	return err == nil && id == after
}

func summarizeWorkload(record workloads.WorkloadRecord) (workloads.WorkloadSummary, error) {
	var spec workloads.JobSpec

	err := json.Unmarshal([]byte(record.Spec), &spec)
	if err != nil || len(spec.Containers) != 1 || spec.Containers[0].Image == "" {
		// A decoder error could include a command or a credential reference.
		return workloads.WorkloadSummary{}, fmt.Errorf(
			"read workload %s: %w",
			record.ID,
			errStoredImage,
		)
	}

	return workloads.WorkloadSummary{
		ID: record.ID, Image: spec.Containers[0].Image,
		Phase: workloadPhase(record.State), CreatedAt: record.CreatedAt,
	}, nil
}

func workloadPhase(state workloads.State) workloads.WorkloadPhase {
	switch state {
	case workloads.WorkloadExited,
		workloads.WorkloadTerminated,
		workloads.WorkloadLost,
		workloads.WorkloadQuarantined:
		return workloads.PhaseFinished
	case workloads.WorkloadRunning, workloads.WorkloadTerminating:
		return workloads.PhaseActive
	case workloads.WorkloadWaiting, workloads.WorkloadProvisioning, workloads.WorkloadCreated:
		return workloads.PhaseWaiting
	}

	return workloads.PhaseWaiting
}
