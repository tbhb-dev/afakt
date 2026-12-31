// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// InsertWorkload takes IDs in the database's spelling. An empty name means no name.
func InsertWorkload(ctx context.Context, database *sql.DB, id, project, name, spec string) error {
	const insert = `INSERT INTO workloads (id, project_id, name, spec, ttl, state, revision)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, 'waiting', 1)`

	_, err := database.ExecContext(ctx, insert, id, project, name, spec, int64(time.Hour))

	return errors.Join(err)
}

const workloadPrefix = "workload_01kc000000e00800000000000"

// databaseKey spells an ID as the database stores it.
func databaseKey(t *testing.T, postgres bool) func(prefix, id string) string {
	t.Helper()

	return func(prefix, identifier string) string {
		t.Helper()

		if !postgres {
			return identifier
		}

		value, err := typeid.UUID(prefix, identifier)
		must(t, err)

		return value
	}
}

// Workloads checks project boundaries, names, and the record after a termination.
func Workloads(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	key := databaseKey(t, postgres)
	ctx := t.Context()

	const other = otherProject

	insert := func(number, project, name string) error {
		id := key("workload", workloadPrefix+number)

		return InsertWorkload(ctx, database, id, key("project", project), name, "{}")
	}
	must(t, insert("1", defaultProject, "build"))
	must(t, insert("2", other, "build"))
	must(t, insert("3", defaultProject, ""))
	must(t, insert("4", defaultProject, ""))
	checkWorkloadList(t, store)
	checkInstances(t, store, database, key, other)

	for _, number := range []string{"2", "9"} {
		_, err := store.Record(ctx, defaultProject, workloadPrefix+number)
		wantError(t, err, workloads.ErrWorkloadNotFound)
	}

	checkByIDs(t, store)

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

// A cursor continues in ID order without counting or exposing another project's rows.
func checkWorkloadList(t *testing.T, store *Server) {
	t.Helper()

	const pageSize = 2

	for _, page := range []struct {
		after string
		ids   []string
	}{
		{after: "", ids: []string{workloadPrefix + "4", workloadPrefix + "3"}},
		{after: workloadPrefix + "3", ids: []string{workloadPrefix + "1"}},
		{after: workloadPrefix + "1", ids: nil},
	} {
		records, total, err := store.ListWorkloadRecords(
			t.Context(),
			defaultProject,
			page.after,
			pageSize,
		)
		must(t, err)

		ids := make([]string, 0, len(records))
		for _, record := range records {
			if record.CreatedAt.IsZero() {
				t.Errorf("missing creation time for %s", record.ID)
			}

			ids = append(ids, record.ID)
		}

		if total != 3 || !slices.Equal(ids, page.ids) {
			t.Errorf("workloads after %q = %v, total %d", page.after, ids, total)
		}
	}
}

// One call takes many IDs, and leaves out those that the project doesn't have.
func checkByIDs(t *testing.T, store *Server) {
	t.Helper()

	ids := []string{workloadPrefix + "3", workloadPrefix + "2", workloadPrefix + "1"}
	found, err := store.GetWorkloadsByIDs(t.Context(), defaultProject, ids)
	must(t, err)

	if len(found) != 2 || found[0].ID != ids[2] || found[1].ID != ids[0] {
		t.Errorf("got %+v", found)
	}

	none, err := store.GetWorkloadsByIDs(t.Context(), defaultProject, nil)
	if err != nil || len(none) != 0 {
		t.Errorf("without an ID: %+v, %v", none, err)
	}

	_, err = store.GetWorkloadsByIDs(t.Context(), defaultProject, []string{"broken"})
	wantError(t, err, typeid.ErrID)
}

func checkLiveStates(t *testing.T, store *Server, database *sql.DB, first string) {
	t.Helper()

	const change = "UPDATE workloads SET state=$1 WHERE id=$2"

	ctx := t.Context()
	_, err := database.ExecContext(ctx, change, "idle", first)
	checkRefusal(t, err, "workloads_state_check")
	_, err = database.ExecContext(ctx, change, "lost", first)
	checkRefusal(t, err, "workloads_state_ended_check")

	live := []workloads.State{
		workloads.WorkloadWaiting,
		workloads.WorkloadProvisioning,
		workloads.WorkloadCreated,
		workloads.WorkloadRunning,
		workloads.WorkloadExited,
		workloads.WorkloadTerminating,
		workloads.WorkloadQuarantined,
	}

	rapid.Check(t, func(run *rapid.T) {
		state := rapid.SampledFrom(live).Draw(run, "state")
		_, err := database.ExecContext(run.Context(), change, state, first)
		expect(run, "state", err, nil)

		got, err := store.Record(run.Context(), defaultProject, workloadPrefix+"1")
		expect(run, "read", err, nil)
		expectSame(run, "state", got.State == state, got.State, state)
	})
}

func finishWorkload(t *testing.T, store *Server, database *sql.DB, first string) {
	t.Helper()

	ctx := t.Context()

	must(t, store.SaveWorkerReport(ctx, firstReport(workerPrefix+"7", "seven")))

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
	want := workloads.WorkloadRecord{
		ID:                     workloadPrefix + "1",
		ProjectID:              defaultProject,
		FirstInstanceID:        instancePrefix + "1",
		Name:                   "build",
		Spec:                   "{}",
		StdinContent:           nil,
		CreatedAt:              start,
		FirstClaimedAt:         start.Add(time.Hour),
		TTL:                    time.Hour,
		LastReservation:        reservation,
		WorkerID:               workerPrefix + "7",
		State:                  workloads.WorkloadTerminated,
		Reason:                 "",
		TerminationRequestedAt: start.Add(requested),
		TerminatedAt:           start.Add(ended),
		EndedAt:                start.Add(ended),
		Revision:               revision,
		DeletionWorkerID:       "",
		DeletionControl:        0,
		FilesLeft:              workloads.FilesLeft{Path: "", Reason: ""},
	}
	got, err := store.Record(ctx, defaultProject, want.ID)
	must(t, err)

	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

const (
	instancePrefix = "workload_instance_01kc000000e00800000000000"
	digest         = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// InsertInstance takes IDs in the database's spelling, like InsertWorkload.
func InsertInstance(
	ctx context.Context,
	database *sql.DB,
	instance, parent, key, command string,
) error {
	const insert = `INSERT INTO workload_instances
		(id, workload_id, project_id, request_namespace, request_key, request_digest, created_at,
		queued_at, command, is_exclusive, state, revision, number)
		SELECT $1, id, project_id, 'api', $3, $4, '2026-12-01T01:00:00.000000Z',
		'2026-12-01T00:00:00.000000Z', $5, false, 'waiting', 1,
		(SELECT coalesce(max(number),0)+1 FROM workload_instances WHERE workload_id=$2)
		FROM workloads WHERE id=$2`

	_, err := database.ExecContext(ctx, insert, instance, parent, key, digest, command)

	return errors.Join(err)
}

func checkInstances(
	t *testing.T,
	store *Server,
	database *sql.DB,
	key func(string, string) string,
	other string,
) {
	t.Helper()

	const parent, first = workloadPrefix + "1", instancePrefix + "1"

	ctx := t.Context()
	insert := func(id, number, request string) error {
		return InsertInstance(ctx, database, key("workload_instance", instancePrefix+id),
			key("workload", workloadPrefix+number), request, `["true"]`)
	}
	must(t, insert("1", "1", "build"))

	for _, ids := range [][3]string{
		{defaultProject, parent, instancePrefix + "9"},
		{defaultProject, workloadPrefix + "3", first},
		{other, parent, first},
	} {
		_, err := store.ReadInstance(ctx, ids[0], ids[1], ids[2])
		wantError(t, err, workloads.ErrWorkloadNotFound)
	}

	const duplicate = "request_key"

	checkRefusal(t, insert("2", "3", "build"), duplicate)
	checkNamespaces(t, database, key, parent)
	checkOpenInstances(t, store, database, func() error { return insert("2", "1", "again") })
	execute(t, database, `UPDATE workload_instances SET state='ended', ended_at=created_at,
		outcome='stopped', is_exclusive=true, exclusive_text='busy',
		active_deadline=3600000000000, revision=2`)
	checkRefusal(t, insert("2", "3", "build"), duplicate)
	must(t, insert("2", "1", "again"))
	must(t, insert("3", "2", "build"))
	must(t, insert("4", "3", "test"))

	checkInstanceRecords(t, store)
	// The instances that stay open belong to no worker, as the later checks expect.
	execute(t, database, "UPDATE workload_instances SET outcome='stopped', ended_at=created_at, "+
		"state='ended' WHERE ended_at IS NULL")
}

// A namespace keeps its keys apart from the other's: the same key is another
// instance there, and no other namespace exists. The workload already has an open
// instance of the first namespace, which it keeps.
func checkNamespaces(
	t *testing.T, database *sql.DB, key func(string, string) string, parent string,
) {
	t.Helper()

	const (
		same       = "build"
		namespaces = 2
		other      = workloadPrefix + "n"
		duplicate  = `INSERT INTO workload_instances (id, workload_id, project_id, request_namespace,
			request_key, request_digest, queued_at, command, is_exclusive, state, revision, number)
			SELECT $1, $2, project_id, $3, request_key, request_digest, queued_at, command,
			is_exclusive, state, revision,
			(SELECT coalesce(max(number),0)+1 FROM workload_instances n WHERE n.workload_id=$2)
			FROM workload_instances WHERE workload_id=$4`
	)

	ctx := t.Context()
	must(t, InsertWorkload(ctx, database, key("workload", other),
		key("project", defaultProject), "", "{}"))

	insert := func(number string, namespace workloads.RequestNamespace) error {
		_, err := database.ExecContext(
			ctx,
			duplicate,
			key("workload_instance", instancePrefix+number),
			key("workload", other),
			string(namespace),
			key("workload", parent),
		)

		return errors.Join(err)
	}

	checkRefusal(t, insert("n", workloads.APIRequests), "request_key")
	checkRefusal(t, insert("n", "launch"), "workload_instances_request_namespace_check")
	must(t, insert("n", workloads.InternalRequests))

	var both int

	const count = "SELECT count(DISTINCT request_namespace) FROM workload_instances WHERE request_key=$1"

	must(t, database.QueryRowContext(ctx, count, same).Scan(&both))

	if both != namespaces {
		t.Errorf("got the key in %d namespaces, want %d", both, namespaces)
	}

	_, err := database.ExecContext(ctx, "UPDATE workload_instances SET state='ended', "+
		"outcome='stopped', ended_at=created_at WHERE workload_id=$1", key("workload", other))
	must(t, err)
	checkRefusal(t, insert("p", workloads.InternalRequests), "request_key")
}

func checkInstanceRecords(t *testing.T, store *Server) {
	t.Helper()

	const parent, first = workloadPrefix + "1", instancePrefix + "1"

	_, err := store.ReadInstance(t.Context(), defaultProject, parent, "broken")
	wantError(t, err, typeid.ErrID)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = store.ReadInstance(ctx, defaultProject, parent, first)
	wantError(t, err, context.Canceled)

	const revision = 2

	age := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	var ended workloads.Instance

	ended.ID, ended.WorkloadID, ended.ProjectID = first, parent, defaultProject
	ended.RequestNamespace = workloads.APIRequests
	ended.RequestKey, ended.RequestDigest, ended.Command = "build", digest, `["true"]`
	ended.CreatedAt, ended.Age, ended.EndedAt = age.Add(time.Hour), age, age.Add(time.Hour)
	ended.ActiveDeadline, ended.Exclusive, ended.ExclusiveText = time.Hour, true, new("busy")
	ended.State, ended.Outcome, ended.Revision = workloads.InstanceEnded, workloads.OutcomeStopped, revision

	open := ended
	open.ID, open.RequestKey, open.State = instancePrefix+"2", "again", workloads.InstanceWaiting
	open.Exclusive, open.ExclusiveText, open.ActiveDeadline = false, nil, 0
	open.EndedAt, open.Outcome, open.Revision = time.Time{}, "", 1

	for _, want := range []workloads.Instance{ended, open} {
		got, err := store.ReadInstance(t.Context(), defaultProject, parent, want.ID)
		must(t, err)

		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}

func checkOpenInstances(
	t *testing.T, store *Server, database *sql.DB, second func() error,
) {
	t.Helper()

	const (
		change    = "UPDATE workload_instances SET state=$1"
		update    = "UPDATE workload_instances SET @column=$1"
		keyLimit  = 255
		textLimit = 1024
	)

	for column, value := range map[string]any{
		"command": "{}", "active_deadline": 0, "exclusive_text": "busy",
		"request_key": strings.Repeat("a", keyLimit+1), "request_digest": strings.ToUpper(digest),
	} {
		query := strings.Replace(update, "@column", column, 1)
		_, err := database.ExecContext(t.Context(), query, value)
		checkRefusal(t, err, "workload_instances_"+column+"_check")
	}

	_, err := database.ExecContext(t.Context(), "UPDATE workload_instances SET revision=0")
	checkRefusal(t, err, "workload_instances_revision_check")

	const long = "UPDATE workload_instances SET is_exclusive=true, exclusive_text=$1"

	_, err = database.ExecContext(t.Context(), long, strings.Repeat("x", textLimit+1))
	checkRefusal(t, err, "workload_instances_exclusive_text_check")

	worker := addWorker(t, store, database)

	for _, state := range []string{"idle", "ended"} {
		_, err := database.ExecContext(t.Context(), change, state)
		checkRefusal(t, err, "workload_instances_state")
	}

	open := []workloads.InstanceState{
		workloads.InstanceHeld, workloads.InstanceWaiting, workloads.InstanceReserved,
		workloads.InstanceWithdrawn, workloads.InstanceClaimed,
	}

	rapid.Check(t, func(run *rapid.T) {
		for _, state := range rapid.Permutation(open).Draw(run, "order") {
			expect(run, "change state", moveInstance(run.Context(), database, state, worker), nil)

			err := second()
			if err == nil || !strings.Contains(err.Error(), "workload_id") {
				run.Fatalf("second open instance in %s: %v", state, err)
			}
		}
	})

	must(t, moveInstance(t.Context(), database, workloads.InstanceWaiting, worker))
}
