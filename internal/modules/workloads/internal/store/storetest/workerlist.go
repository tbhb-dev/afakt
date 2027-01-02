// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"maps"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// WorkerList checks what a read of workers returns. It leaves the table empty.
func WorkerList(t *testing.T, store *Server, database *sql.DB) {
	t.Helper()

	ctx := t.Context()
	execute(t, database, "DELETE FROM workers")

	found, err := store.ListWorkers(ctx)
	must(t, err)

	if len(found) != 0 {
		t.Fatalf("in an empty table: %+v", found)
	}

	want := sample(workerPrefix+"1", "studio")
	must(t, store.SaveWorkerReport(ctx, want))
	must(t, store.SaveWorkerReport(ctx, sample(workerPrefix+"2", "gone")))
	execute(t, database, "UPDATE workers SET removed_at=reported_at WHERE name='gone'")
	execute(t, database, `UPDATE workers SET revision=3,is_unschedulable=true,
		user_labels='{"network":"home"}' WHERE name='studio'`)

	found, err = store.ListWorkers(ctx)
	must(t, err)

	if len(found) != 1 || found == nil {
		t.Fatalf("got %+v, want the worker that nobody removed", found)

		return // for nilaway, which doesn't see that Fatal ends the test
	}

	got := found[0]
	// Neither number is part of what people see.
	want.Run, want.Sequence = 0, 0

	if !reflect.DeepEqual(got.Report, want) || got.Revision != 3 || !got.Unschedulable ||
		!maps.Equal(got.UserLabels, map[string]string{"network": "home"}) ||
		time.Since(got.ReportedAt).Abs() > time.Minute {
		t.Errorf("got %+v, want %+v", got, want)
	}

	checkReadWorker(t, store, got)
	execute(t, database, "DELETE FROM workers")
}

// checkReadWorker reads the one worker by its name and by its ID, and no removed one.
func checkReadWorker(t *testing.T, store *Server, listed workloads.WorkerRecord) {
	t.Helper()

	ctx := t.Context()

	for _, ref := range []string{listed.Name, listed.ID} {
		got, err := store.ReadWorker(ctx, ref)
		must(t, err)

		if got.ID != listed.ID || got.Revision != listed.Revision ||
			!reflect.DeepEqual(got.Report, listed.Report) {
			t.Errorf("%s: got %+v, want %+v", ref, got, listed)
		}
	}

	for _, ref := range []string{"gone", workerPrefix + "2", workerPrefix + "3", "nobody", ""} {
		_, err := store.ReadWorker(ctx, ref)
		wantError(t, err, workloads.ErrWorkerNotFound)
	}
}

// sample is a first report with a value of its own in every field.
func sample(identifier, name string) workloads.Report {
	const (
		all, free, gib = 12, 10, 1 << 30
		memory, room   = 64 * gib, 56 * gib
		overhead       = 512 << 20
		run, sequence  = 4, 5
		two, one       = 2, 1
	)

	return workloads.Report{
		ID:           identifier,
		Name:         name,
		Version:      "v0.1.0",
		OS:           macOS,
		Architecture: macArch,
		Hypervisor:   "vz",
		Run:          run,
		Sequence:     sequence,

		IsolationLevel: workloads.HyperVGroup,
		Capacity: workloads.WorkerResources{
			CPUs:        all,
			MemoryBytes: memory,
			Workloads:   two,
		},
		Allocatable: workloads.WorkerResources{
			CPUs:        free,
			MemoryBytes: room,
			Workloads:   one,
		},
		OverheadMemoryBytes: overhead,
		NotReadyReason:      "NoHypervisor",
		Instances:           nil,
		Complete:            false,
		Control:             nil,
	}
}
