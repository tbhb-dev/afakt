// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// shownDeletions is how many of them a failure shows.
const shownDeletions = 3

// A worker hears of its oldest deletions, at most as many as one answer has. What
// a deletion writes comes back as it was, and a terminated workload is in no list.
func checkDeletions(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)

	const count = workloads.MaxDeletions + 1

	ids := make([]string, count)
	// The newest number goes to the first workload, so the order is the numbers'.
	for index := range ids {
		ids[index] = fixture.parents[fixture.instance(ctx, t)]
		fixture.saveDeletion(ctx, t, ids[index], func(record *workloads.WorkloadRecord) {
			record.DeletionWorkerID, record.DeletionControl = mine.id, int64(count-index)
		})
	}

	got, err := fixture.records.Deletions(ctx, mine.id)
	must(t, err)

	want := make([]workloads.Deletion, 0, workloads.MaxDeletions)
	for index := count - 1; len(want) < workloads.MaxDeletions; index-- {
		want = append(want, workloads.Deletion{
			WorkloadID: ids[index], Number: int64(count - index),
		})
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %d deletions, from %+v", len(got), got[:min(len(got), shownDeletions)])
	}

	theirs, err := fixture.records.Deletions(ctx, other.id)
	must(t, err)

	if len(theirs) != 0 {
		t.Errorf("another worker got %+v", theirs)
	}

	fixture.checkDeletionRecord(ctx, t, ids[0])
}

// checkDeletionRecord writes files left and then the end of the workload with this
// ID, and reads each back.
func (l *lifecycle) checkDeletionRecord(ctx context.Context, t *testing.T, workloadID string) {
	t.Helper()

	// A reason can be empty.
	for _, left := range []workloads.FilesLeft{
		{Path: "/w/disk", Reason: "permission denied"},
		{Path: "/w/disk", Reason: ""},
		{Path: "", Reason: ""},
	} {
		l.saveDeletion(ctx, t, workloadID, func(record *workloads.WorkloadRecord) {
			record.DeletionWorkerID, record.DeletionControl, record.FilesLeft = "", 0, left
		})

		record, err := l.records.Record(ctx, defaultProject, workloadID)
		must(t, err)

		if record.FilesLeft != left || record.DeletionWorkerID != "" ||
			record.DeletionControl != 0 {
			t.Errorf("saved %+v, read %+v", left, record)
		}
	}

	_, before, err := l.records.ListWorkloadRecords(ctx, defaultProject, "", 1)
	must(t, err)

	l.saveDeletion(ctx, t, workloadID, func(record *workloads.WorkloadRecord) {
		record.State, record.TerminatedAt = workloads.WorkloadTerminated, time.Now()
		record.EndedAt = record.TerminatedAt
	})

	page, after, err := l.records.ListWorkloadRecords(ctx, defaultProject, "", count(before))
	must(t, err)

	listed := slices.ContainsFunc(page, func(record workloads.WorkloadRecord) bool {
		return record.ID == workloadID
	})
	if after != before-1 || listed {
		t.Errorf("a terminated workload: %d in the list before, %d after", before, after)
	}
}

// count is a page's size for total workloads.
func count(total int) int { return max(total, 1) }

func (l *lifecycle) saveDeletion(
	ctx context.Context, t *testing.T, workloadID string, change func(*workloads.WorkloadRecord),
) {
	t.Helper()

	must(t, l.records.InTx(ctx, func(ctx context.Context) error {
		record, err := l.records.LockWorkload(ctx, workloadID)
		if err != nil {
			return err
		}

		change(&record)

		return l.records.SaveWorkload(ctx, record)
	}))
}
