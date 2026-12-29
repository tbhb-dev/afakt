// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// InsertWorkload takes IDs in the database's spelling. An empty name means no name.
func InsertWorkload(ctx context.Context, database *sql.DB, id, project, name, spec string) error {
	const insert = `INSERT INTO workloads (id, project_id, name, spec, ttl, state, revision)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, 'waiting', 1)`

	_, err := database.ExecContext(ctx, insert, id, project, name, spec, int64(time.Hour))

	return errors.Join(err)
}

const workloadPrefix = "workload_01kc000000e00800000000000"

// Workloads checks project boundaries, names, and the record after a termination.
func Workloads(t *testing.T, store records.Store, database *sql.DB, postgres bool) {
	t.Helper()

	const other = "project_01kc000000e008000000000002"

	key := func(prefix, id string) string {
		if !postgres {
			return id
		}

		value, err := typeid.UUID(prefix, id)
		must(t, err)

		return value
	}

	const addProject = "INSERT INTO projects (id, name) VALUES ($1, 'other')"

	ctx := t.Context()
	_, err := database.ExecContext(ctx, addProject, key("project", other))
	must(t, err)

	insert := func(number, project, name string) error {
		id := key("workload", workloadPrefix+number)

		return InsertWorkload(ctx, database, id, key("project", project), name, "{}")
	}
	must(t, insert("1", defaultProject, "build"))
	must(t, insert("2", other, "build"))
	must(t, insert("3", defaultProject, ""))
	must(t, insert("4", defaultProject, ""))

	for _, number := range []string{"2", "9"} {
		_, err = store.ReadWorkload(ctx, defaultProject, workloadPrefix+number)
		wantError(t, err, workload.ErrNotFound)
	}

	first := key("workload", workloadPrefix+"1")
	checkLiveStates(t, store, database, first)

	duplicate := "workloads.project_id, workloads.name"
	if postgres {
		duplicate = "workloads_project_id_name_key"
	}

	checkRefusal(t, insert("5", defaultProject, "build"), duplicate)

	finishWorkload(t, store, database, first)
	must(t, insert("5", defaultProject, "build"))

	const lose = "UPDATE workloads SET state='lost', ended_at=created_at WHERE ended_at IS NULL"

	execute(t, database, lose)
	must(t, insert("6", defaultProject, "build"))
}

func checkLiveStates(t *testing.T, store records.Store, database *sql.DB, first string) {
	t.Helper()

	const change = "UPDATE workloads SET state=$1 WHERE id=$2"

	ctx := t.Context()
	_, err := database.ExecContext(ctx, change, "idle", first)
	checkRefusal(t, err, "workloads_state_check")
	_, err = database.ExecContext(ctx, change, "lost", first)
	checkRefusal(t, err, "workloads_state_ended_check")

	live := []workload.State{
		workload.Waiting, workload.Provisioning, workload.Created,
		workload.Running, workload.Exited, workload.Terminating, workload.Quarantined,
	}

	rapid.Check(t, func(run *rapid.T) {
		state := rapid.SampledFrom(live).Draw(run, "state")
		_, err := database.ExecContext(run.Context(), change, state, first)
		expect(run, "state", err, nil)

		got, err := store.ReadWorkload(run.Context(), defaultProject, workloadPrefix+"1")
		expect(run, "read", err, nil)
		expectSame(run, "state", got.State == state, got.State, state)
	})
}

func finishWorkload(t *testing.T, store records.Store, database *sql.DB, first string) {
	t.Helper()

	ctx := t.Context()

	var report worker.Report

	report.ID, report.Name = workerPrefix+"7", "seven"
	report.OS, report.Architecture, report.Version = "linux", "amd64", "test"
	must(t, store.SaveWorkerReport(ctx, report))

	const finish = `UPDATE workloads SET created_at='2026-12-01T00:00:00.000000Z',
		first_claimed_at='2026-12-01T01:00:00.000000Z', last_reservation=2,
		worker_id=(SELECT id FROM workers WHERE name='seven'),
		state='terminated', termination_requested_at='2026-12-01T02:00:00.000000Z',
		terminated_at='2026-12-01T03:00:00.000000Z', ended_at='2026-12-01T03:00:00.000000Z',
		revision=4 WHERE id=$1`

	_, err := database.ExecContext(ctx, finish, first)
	must(t, err)

	const reservation, revision, requested, ended = 2, 4, 2 * time.Hour, 3 * time.Hour

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	want := workload.Record{
		ID: workloadPrefix + "1", ProjectID: defaultProject, Name: "build", Spec: "{}",
		CreatedAt: start, FirstClaimedAt: start.Add(time.Hour), TTL: time.Hour,
		LastReservation: reservation, WorkerID: report.ID, State: workload.Terminated,
		TerminationRequestedAt: start.Add(requested), TerminatedAt: start.Add(ended),
		EndedAt: start.Add(ended), Revision: revision,
	}
	got, err := store.ReadWorkload(ctx, defaultProject, want.ID)
	must(t, err)

	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
