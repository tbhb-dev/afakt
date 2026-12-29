// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/typeid"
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
func Workloads(t *testing.T, store records.Store, database *sql.DB, postgres bool) {
	t.Helper()

	const other = "project_01kc000000e008000000000002"

	key := databaseKey(t, postgres)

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
	checkStarts(t, store, database, key, other)

	for _, number := range []string{"2", "9"} {
		_, err = store.ReadWorkload.Record(ctx, defaultProject, workloadPrefix+number)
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

		got, err := store.ReadWorkload.Record(run.Context(), defaultProject, workloadPrefix+"1")
		expect(run, "read", err, nil)
		expectSame(run, "state", got.State == state, got.State, state)
	})
}

func finishWorkload(t *testing.T, store records.Store, database *sql.DB, first string) {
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
	want := workload.Record{
		ID: workloadPrefix + "1", ProjectID: defaultProject, Name: "build", Spec: "{}",
		CreatedAt: start, FirstClaimedAt: start.Add(time.Hour), TTL: time.Hour,
		LastReservation: reservation, WorkerID: workerPrefix + "7", State: workload.Terminated,
		Reason:                 "",
		TerminationRequestedAt: start.Add(requested), TerminatedAt: start.Add(ended),
		EndedAt: start.Add(ended), Revision: revision,
	}
	got, err := store.ReadWorkload.Record(ctx, defaultProject, want.ID)
	must(t, err)

	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

const (
	startPrefix = "workload_start_01kc000000e00800000000000"
	digest      = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// InsertReserved adds a workload of its own with a start that's reserved for the
// worker since long ago. The number tells it from others, and is its request
// key. It takes IDs in SQLite's spelling.
func InsertReserved(ctx context.Context, database *sql.DB, number, workerID string) error {
	parent, start := workloadPrefix+number, startPrefix+number

	err := InsertWorkload(ctx, database, parent, defaultProject, "", "{}")
	if err == nil {
		err = InsertStart(ctx, database, start, parent, number, `["true"]`)
	}

	if err == nil {
		_, err = database.ExecContext(ctx, `UPDATE workload_starts SET state='reserved',
			worker_id=$2, reservation_no=1, reserved_at='2026-01-01T00:00:00.000000Z'
			WHERE id=$1`, start, workerID)
	}

	return errors.Join(err)
}

// InsertStart takes IDs in the database's spelling, like InsertWorkload.
func InsertStart(ctx context.Context, database *sql.DB, start, parent, key, command string) error {
	const insert = `INSERT INTO workload_starts
		(id, workload_id, project_id, request_namespace, request_key, request_digest, created_at,
		queued_at, command, is_exclusive, state, revision)
		SELECT $1, id, project_id, 'api', $3, $4, '2026-12-01T01:00:00.000000Z',
		'2026-12-01T00:00:00.000000Z', $5, false, 'waiting', 1 FROM workloads WHERE id=$2`

	_, err := database.ExecContext(ctx, insert, start, parent, key, digest, command)

	return errors.Join(err)
}

func checkStarts(
	t *testing.T,
	store records.Store,
	database *sql.DB,
	key func(string, string) string,
	other string,
) {
	t.Helper()

	const parent, first = workloadPrefix + "1", startPrefix + "1"

	ctx := t.Context()
	insert := func(id, number, request string) error {
		return InsertStart(ctx, database, key("workload_start", startPrefix+id),
			key("workload", workloadPrefix+number), request, `["true"]`)
	}
	must(t, insert("1", "1", "build"))

	for _, ids := range [][3]string{
		{defaultProject, parent, startPrefix + "9"},
		{defaultProject, workloadPrefix + "3", first},
		{other, parent, first},
	} {
		_, err := store.ReadWorkload.Start(ctx, ids[0], ids[1], ids[2])
		wantError(t, err, workload.ErrNotFound)
	}

	const duplicate = "request_key"

	checkRefusal(t, insert("2", "3", "build"), duplicate)
	checkNamespaces(t, database, key, parent)
	checkOpenStarts(t, store, database, func() error { return insert("2", "1", "again") })
	execute(t, database, `UPDATE workload_starts SET state='ended', ended_at=created_at,
		outcome='stopped', is_exclusive=true, exclusive_text='busy',
		active_deadline=3600000000000, revision=2`)
	checkRefusal(t, insert("2", "3", "build"), duplicate)
	must(t, insert("2", "1", "again"))
	must(t, insert("3", "2", "build"))
	must(t, insert("4", "3", "test"))

	checkStartRecords(t, store)
	// The starts that stay open belong to no worker, as the later checks expect.
	execute(t, database, "UPDATE workload_starts SET outcome='stopped', ended_at=created_at, "+
		"state='ended' WHERE ended_at IS NULL")
}

// A namespace keeps its keys apart from the other's: the same key is another
// start there, and no other namespace exists. The workload already has an open
// start of the first namespace, which it keeps.
func checkNamespaces(
	t *testing.T, database *sql.DB, key func(string, string) string, parent string,
) {
	t.Helper()

	const (
		same       = "build"
		namespaces = 2
		other      = workloadPrefix + "n"
		duplicate  = `INSERT INTO workload_starts (id, workload_id, project_id, request_namespace,
			request_key, request_digest, queued_at, command, is_exclusive, state, revision)
			SELECT $1, $2, project_id, $3, request_key, request_digest, queued_at, command,
			is_exclusive, state, revision FROM workload_starts WHERE workload_id=$4`
	)

	ctx := t.Context()
	must(t, InsertWorkload(ctx, database, key("workload", other),
		key("project", defaultProject), "", "{}"))

	insert := func(number string, namespace workload.RequestNamespace) error {
		_, err := database.ExecContext(ctx, duplicate, key("workload_start", startPrefix+number),
			key("workload", other), string(namespace), key("workload", parent))

		return errors.Join(err)
	}

	checkRefusal(t, insert("n", workload.APIRequests), "request_key")
	checkRefusal(t, insert("n", "launch"), "workload_starts_request_namespace_check")
	must(t, insert("n", workload.InternalRequests))

	var both int

	const count = "SELECT count(DISTINCT request_namespace) FROM workload_starts WHERE request_key=$1"

	must(t, database.QueryRowContext(ctx, count, same).Scan(&both))

	if both != namespaces {
		t.Errorf("got the key in %d namespaces, want %d", both, namespaces)
	}

	_, err := database.ExecContext(ctx, "UPDATE workload_starts SET state='ended', "+
		"outcome='stopped', ended_at=created_at WHERE workload_id=$1", key("workload", other))
	must(t, err)
	checkRefusal(t, insert("p", workload.InternalRequests), "request_key")
}

func checkStartRecords(t *testing.T, store records.Store) {
	t.Helper()

	const parent, first = workloadPrefix + "1", startPrefix + "1"

	_, err := store.ReadWorkload.Start(t.Context(), defaultProject, parent, "broken")
	wantError(t, err, typeid.ErrID)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = store.ReadWorkload.Start(ctx, defaultProject, parent, first)
	wantError(t, err, context.Canceled)

	const revision = 2

	age := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	var ended workload.Start

	ended.ID, ended.WorkloadID, ended.ProjectID = first, parent, defaultProject
	ended.RequestNamespace = workload.APIRequests
	ended.RequestKey, ended.RequestDigest, ended.Command = "build", digest, `["true"]`
	ended.CreatedAt, ended.Age, ended.EndedAt = age.Add(time.Hour), age, age.Add(time.Hour)
	ended.ActiveDeadline, ended.Exclusive, ended.ExclusiveText = time.Hour, true, new("busy")
	ended.State, ended.Outcome, ended.Revision = workload.StartEnded, workload.Stopped, revision

	open := ended
	open.ID, open.RequestKey, open.State = startPrefix+"2", "again", workload.StartWaiting
	open.Exclusive, open.ExclusiveText, open.ActiveDeadline = false, nil, 0
	open.EndedAt, open.Outcome, open.Revision = time.Time{}, "", 1

	for _, want := range []workload.Start{ended, open} {
		got, err := store.ReadWorkload.Start(t.Context(), defaultProject, parent, want.ID)
		must(t, err)

		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}

func checkOpenStarts(
	t *testing.T, store records.Store, database *sql.DB, second func() error,
) {
	t.Helper()

	const (
		change    = "UPDATE workload_starts SET state=$1"
		update    = "UPDATE workload_starts SET @column=$1"
		keyLimit  = 255
		textLimit = 1024
	)

	for column, value := range map[string]any{
		"command": "{}", "active_deadline": 0, "exclusive_text": "busy",
		"request_key": strings.Repeat("a", keyLimit+1), "request_digest": strings.ToUpper(digest),
	} {
		query := strings.Replace(update, "@column", column, 1)
		_, err := database.ExecContext(t.Context(), query, value)
		checkRefusal(t, err, "workload_starts_"+column+"_check")
	}

	_, err := database.ExecContext(t.Context(), "UPDATE workload_starts SET revision=0")
	checkRefusal(t, err, "workload_starts_revision_check")

	const long = "UPDATE workload_starts SET is_exclusive=true, exclusive_text=$1"

	_, err = database.ExecContext(t.Context(), long, strings.Repeat("x", textLimit+1))
	checkRefusal(t, err, "workload_starts_exclusive_text_check")

	worker := addWorker(t, store, database)

	for _, state := range []string{"idle", "ended"} {
		_, err := database.ExecContext(t.Context(), change, state)
		checkRefusal(t, err, "workload_starts_state")
	}

	open := []workload.StartState{
		workload.StartHeld, workload.StartWaiting, workload.StartReserved,
		workload.StartWithdrawn, workload.StartClaimed,
	}

	rapid.Check(t, func(run *rapid.T) {
		for _, state := range rapid.Permutation(open).Draw(run, "order") {
			expect(run, "change state", moveStart(run.Context(), database, state, worker), nil)

			err := second()
			if err == nil || !strings.Contains(err.Error(), "workload_id") {
				run.Fatalf("second open start in %s: %v", state, err)
			}
		}
	})

	must(t, moveStart(t.Context(), database, workload.StartWaiting, worker))
}
