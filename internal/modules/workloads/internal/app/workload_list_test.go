// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const (
	firstWorkload  = "workload_01kc000000e008000000000002"
	secondWorkload = "workload_01kc000000e008000000000001"
	imageSpec      = `{"containers":[{"image":"example.test/image"}]}`
)

type workloadRecords []workloads.WorkloadRecord

func (records workloadRecords) ListWorkloadRecords(
	_ context.Context, _, _ string, limit int,
) ([]workloads.WorkloadRecord, int, error) {
	return records[:min(limit, len(records))], len(records), nil
}

func TestListWorkloads(t *testing.T) {
	t.Parallel()

	records := make(workloadRecords, 2)
	records[0].ID, records[0].Spec, records[0].State = firstWorkload, imageSpec, workloads.WorkloadRunning
	records[1].ID, records[1].Spec, records[1].State = secondWorkload, imageSpec, workloads.WorkloadExited

	page, err := app.ListWorkloads(t.Context(), records, "", "", 1)
	if err != nil || page.Total != 2 || page.NextAfter != firstWorkload {
		t.Fatalf("first page = %+v, %v", page, err)
	}

	checkSummary(t, page, firstWorkload, workloads.PhaseActive)

	page, err = app.ListWorkloads(t.Context(), records[1:], "", page.NextAfter, 1)
	if err != nil || page.NextAfter != "" {
		t.Fatalf("last page = %+v, %v", page, err)
	}

	checkSummary(t, page, secondWorkload, workloads.PhaseFinished)
}

func TestListWaitingWorkload(t *testing.T) {
	t.Parallel()

	var record workloads.WorkloadRecord

	record.ID, record.Spec, record.State = firstWorkload, imageSpec, workloads.WorkloadWaiting

	page, err := app.ListWorkloads(t.Context(), workloadRecords{record}, "", "", 1)
	if err != nil {
		t.Fatal(err)
	}

	checkSummary(t, page, firstWorkload, workloads.PhaseWaiting)
}

func checkSummary(
	t *testing.T,
	page workloads.WorkloadPage,
	workloadID string,
	phase workloads.WorkloadPhase,
) {
	t.Helper()

	if len(page.Workloads) != 1 || page.Workloads[0].ID != workloadID ||
		page.Workloads[0].Phase != phase || page.Workloads[0].Image != "example.test/image" {
		t.Fatalf("workload summaries = %+v", page.Workloads)
	}
}

func TestListWorkloadsRejectsInvalidPages(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		after string
		limit int
	}{
		{after: "", limit: 0},
		{after: "", limit: workloads.MaxWorkloadListLimit + 1},
		{after: "invalid", limit: 1},
		{after: "01kc000000e008000000000002", limit: 1},
	} {
		_, err := app.ListWorkloads(t.Context(), workloadRecords{}, "", test.after, test.limit)
		if !errors.Is(err, workloads.ErrInvalidWorkloadPage) {
			t.Errorf("ListWorkloads(%q, %d) = %v", test.after, test.limit, err)
		}
	}
}
