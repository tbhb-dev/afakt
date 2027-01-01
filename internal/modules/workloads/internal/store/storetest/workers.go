// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Each query gives the name, type, nullability and default for every worker column.
const (
	PostgresWorkerColumns = `SELECT column_name, udt_name, is_nullable = 'YES', coalesce(column_default, '')
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'workers'`
	SQLiteWorkerColumns = `SELECT name, lower(type), "notnull" = 0, coalesce(dflt_value, '')
		FROM pragma_table_info('workers')`
)

func checkWorkerColumns(t *testing.T, database *sql.DB, query string) {
	t.Helper()

	rows, err := database.QueryContext(t.Context(), query)
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	const text = "text"

	identifier, flag, count, labels, instant, now := "uuid", "bool", "int8", "jsonb", "timestamptz", "now()"
	binary := "bytea"

	if query == SQLiteWorkerColumns {
		identifier, flag, count, labels, instant = text, "integer", "integer", text, text
		now, binary = "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')", "blob"
	}

	want := map[string]string{
		"id": identifier, "created_at": instant + "=" + now, "updated_at": instant + "=" + now,
		"revision": count, "name": text, "is_unschedulable": flag, "user_labels": labels,
		"os": text, "architecture": text, "hypervisor": text, "version": text,
		"worker_not_ready_reason": text, "reported_at": instant, "removed_at": instant,
		"lasting_public_key": binary,
	}

	// The migration that added it needs a default for the rows that were there.
	want["isolation_level"] = text + "=''"
	if query == PostgresWorkerColumns {
		want["isolation_level"] += "::text"
	}

	for column := range strings.FieldsSeq(workerCounts) {
		want[column] = count + "=0"
	}

	for rows.Next() {
		var (
			name, kind, value string
			nullable          bool
		)

		must(t, rows.Scan(&name, &kind, &nullable, &value))

		if value != "" {
			kind += "=" + value
		}

		if kind != want[name] ||
			nullable != (name == "removed_at" || name == "lasting_public_key") {
			t.Errorf("%s: got %s (nullable %t), want %s", name, kind, nullable, want[name])
		}

		delete(want, name)
	}

	must(t, rows.Err())

	if len(want) != 0 {
		t.Errorf("missing columns: %v", want)
	}
}

const workerCounts = `capacity_cpus capacity_memory_bytes capacity_workloads
	allocatable_cpus allocatable_memory_bytes allocatable_workloads
	overhead_memory_bytes report_run report_sequence control_no`

// Workers checks the columns and constraints of a worker after all migrations.
func Workers(t *testing.T, database *sql.DB, columns string) {
	t.Helper()

	checkWorkerColumns(t, database, columns)

	const (
		update      = "UPDATE workers SET @column = $1, updated_at = CURRENT_TIMESTAMP"
		remove      = "UPDATE workers SET removed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP"
		nameLimit   = 63
		reasonLimit = 128
		insert      = `INSERT INTO workers (id, name, revision, is_unschedulable, user_labels, os,
			architecture, hypervisor, version, worker_not_ready_reason, reported_at)
			VALUES ($1, $2, 1, false, '{}', 'linux', 'amd64', '', 'dev', '', CURRENT_TIMESTAMP)`
		first  = "01980000-0000-7000-8000-000000000001"
		second = "01980000-0000-7000-8000-000000000002"
	)

	ctx := t.Context()
	name := "a-1" + strings.Repeat("b", nameLimit-len("a-1"))
	_, err := database.ExecContext(ctx, insert, first, name)
	must(t, err)

	for _, invalid := range []string{"", "X", "1x", "a_b", name + "c"} {
		_, err = database.ExecContext(ctx, insert, second, invalid)
		checkRefusal(t, err, "workers_name_check")
	}

	bad := map[string]any{
		"revision": 0, "user_labels": "[]", "os": "", "architecture": "", "version": "",
		"hypervisor": name + "c", "worker_not_ready_reason": strings.Repeat("x", reasonLimit+1),
	}

	duplicate := "workers_name_key"

	if columns == SQLiteWorkerColumns {
		bad["is_unschedulable"] = 2
		duplicate = "workers.name"
	}

	for column := range strings.FieldsSeq(workerCounts) {
		bad[column] = -1
	}

	for column, value := range bad {
		// Column names come only from the test. Bind the values for both drivers.
		query := strings.Replace(update, "@column", column, 1)
		_, err = database.ExecContext(ctx, query, value)
		checkRefusal(t, err, "workers_"+column+"_check")
	}

	_, err = database.ExecContext(ctx, insert, second, name)
	checkRefusal(t, err, duplicate)

	execute(t, database, remove)

	_, err = database.ExecContext(ctx, insert, second, name)
	must(t, err)
}

const workerPrefix = "worker_01kc000000e00800000000000"

// The platform of the reports that come from a Mac.
const (
	macOS   = "macos"
	macArch = "arm64"
)

// How long BlockedReport waits for the save, and how long one look for it takes.
const (
	blockedWait = 3 * time.Second
	probeWait   = 20 * time.Millisecond
)

// BlockedReport checks that a save which waits for another writer's lock ends with its
// context, so that a server that stops doesn't wait for the database.
func BlockedReport(t *testing.T, store *Server, driver, path string) {
	t.Helper()

	var report workloads.Report

	report.ID, report.Name = workerPrefix+"9", "blocked"
	report.OS, report.Architecture, report.Version = macOS, macArch, "new"
	report.Sequence = 1
	must(t, store.SaveWorkerReport(t.Context(), report))

	database := OpenSQL(t, driver, path)
	lock, err := database.BeginTx(t.Context(), nil)
	must(t, err)

	defer func() { must(t, lock.Rollback()) }()

	_, err = lock.ExecContext(t.Context(), "UPDATE workers SET name=name WHERE name='blocked'")
	must(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	saved := make(chan error, 1)
	report.Sequence = 2

	go func() { saved <- store.SaveWorkerReport(ctx, report) }()

	waitForBlockedSave(t, store, driver, lock)
	cancel()

	select {
	case err = <-saved:
		wantError(t, err, context.Canceled)
	case <-time.After(blockedWait):
		t.Error("the save didn't end with its context")
	}
}

func waitForBlockedSave(t *testing.T, store *Server, driver string, lock *sql.Tx) {
	t.Helper()

	// SQLite has one connection, which the blocked writer holds. PostgreSQL
	// can tell us directly when another transaction waits for this one.
	wait, cancel := context.WithTimeout(t.Context(), blockedWait)
	defer cancel()

	if driver == postgresDriver {
		const blocked = `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE pg_backend_pid() = ANY(pg_blocking_pids(pid)))`

		var waiting bool
		for !waiting {
			must(t, lock.QueryRowContext(wait, blocked).Scan(&waiting))
		}

		return
	}

	for wait.Err() == nil {
		probe, end := context.WithTimeout(wait, probeWait)
		busy := !store.Connected(probe)

		end()

		if busy {
			break
		}
	}

	must(t, wait.Err())
}

// WorkerReports checks two independent writers and the row left after both close.
func WorkerReports(t *testing.T, first, second *Server, driver, path string) {
	t.Helper()

	var report workloads.Report

	report.ID, report.Name = workerPrefix+"1", "studio"
	report.OS, report.Architecture = macOS, macArch
	report.Version, report.Run, report.Sequence = "old", 1, 9
	database := OpenSQL(t, driver, path)

	t.Run("never joined", func(t *testing.T) { neverJoined(t, first, database, report) })
	t.Run("two runs", func(t *testing.T) { twoRuns(t, first, second, database, report) })
	t.Run("sequences", func(t *testing.T) { reportSequences(t, first, database, driver, report) })

	ctx := t.Context()
	execute(t, database, "DELETE FROM workers")
	must(t, first.SaveWorkerReport(ctx, report))
	execute(t, database, `UPDATE workers SET revision=3,is_unschedulable=true,user_labels='{"a":1}'
		WHERE name='studio' AND version='old'`)

	old := report
	report.Name, report.Version, report.Run, report.Sequence = "renamed", "new", 2, 2
	must(t, second.SaveWorkerReport(ctx, report))

	// Neither a stale report nor one of an older run can refresh either timestamp.
	const stamp = "2001-01-01T00:00:00.000000Z"

	_, err := database.ExecContext(ctx, "UPDATE workers SET updated_at=$1,reported_at=$1", stamp)
	must(t, err)

	wantError(t, first.SaveWorkerReport(ctx, old), workloads.ErrRunSuperseded)
	old.Run, old.Sequence = 2, 1
	must(t, second.SaveWorkerReport(ctx, old))
	old.Sequence++
	must(t, first.SaveWorkerReport(ctx, old))

	execute(t, database, "UPDATE workers SET removed_at=reported_at WHERE name='studio'")
	wantError(t, first.SaveWorkerReport(ctx, report), workloads.ErrRemoved)
	must(t, errors.Join(first.Close(), second.Close(), database.Close()))

	// A report never renames its worker, so the name is the one of the join.
	const saved = `SELECT 1 FROM workers WHERE updated_at=$1 AND reported_at=$1 AND
		name='studio' AND version='new' AND revision=3 AND is_unschedulable AND user_labels='{"a":1}'
		AND report_run=2 AND report_sequence=2 AND removed_at IS NOT NULL`

	must(t, OpenSQL(t, driver, path).QueryRowContext(ctx, saved, stamp).Scan(new(int)))
}

// neverJoined checks that a report makes no worker.
func neverJoined(t *testing.T, store *Server, database *sql.DB, report workloads.Report) {
	t.Helper()

	ctx := t.Context()
	execute(t, database, "DELETE FROM workers")
	wantError(t, store.Report(ctx, report), workloads.ErrWorkerNotFound)

	const none = "SELECT 1 WHERE (SELECT count(*) FROM workers)=0"

	must(t, database.QueryRowContext(ctx, none).Scan(new(int)))
}

// twoRuns checks two programs of one worker that report at once: the newer run
// stays, and the older one is told of it unless it came first.
func twoRuns(
	t *testing.T, first, second *Server, database *sql.DB, old workloads.Report,
) {
	t.Helper()

	ctx := t.Context()
	next := old
	next.Run, next.Sequence = 2, 1

	for _, pair := range [][2]workloads.Report{{old, next}, {next, old}} {
		execute(t, database, "DELETE FROM workers")
		must(t, first.Enroll(ctx, old.ID, old.Name))

		done := make(chan error, 1)

		go func() { done <- first.Report(ctx, pair[0]) }()

		errs := [2]error{1: second.Report(ctx, pair[1])}
		errs[0] = <-done

		for i, report := range pair {
			if report.Run == old.Run && errors.Is(errs[i], workloads.ErrRunSuperseded) {
				continue
			}

			must(t, errs[i])
		}

		const newest = "SELECT 1 FROM workers WHERE report_run=2 AND report_sequence=1"

		must(t, database.QueryRowContext(ctx, newest).Scan(new(int)))
		wantError(t, first.Report(ctx, old), workloads.ErrRunSuperseded)
	}
}

type savedReport struct {
	name string
	pair [2]int
}

func reportSequences(
	t *testing.T, store *Server, database *sql.DB, driver string, report workloads.Report,
) {
	t.Helper()

	rapid.Check(t, func(run *rapid.T) {
		_, err := database.ExecContext(run.Context(), "DELETE FROM workers")
		expect(run, "clear", err, nil)

		const runs, sequences = 3, 4

		want, removed := map[string]savedReport{}, map[string]bool{}
		numbers := []string{"1", "2", "3", "4", "5"}
		ids := rapid.SampledFrom(numbers)

		for _, number := range numbers {
			identifier := workerPrefix + number
			expect(run, "join", store.Enroll(run.Context(), identifier, "w"+number), nil)
			want[identifier] = savedReport{name: "w" + number, pair: [2]int{}}
		}

		run.Repeat(actions{"remove": func(run *rapid.T) {
			identifier := workerPrefix + ids.Draw(run, "id")

			var refused error
			if _, live := want[identifier]; !live {
				refused = workloads.ErrWorkerNotFound
			} else {
				delete(want, identifier)

				removed[identifier] = true
			}

			_, err := store.RemoveWorker(run.Context(), identifier, 1, false)
			expect(run, "remove", err, refused)
			got := readReports(run, database, driver)
			expectSame(run, "workers", maps.Equal(got, want), got, want)
		}, "report": func(run *rapid.T) {
			report.ID = workerPrefix + ids.Draw(run, "id")
			report.Name = rapid.SampledFrom([]string{"a", "b", "c"}).Draw(run, "name")
			report.Run = rapid.Int64Range(1, runs).Draw(run, "run")
			report.Sequence = rapid.IntRange(1, sequences).Draw(run, "sequence")

			refused := workloads.ErrRemoved
			if !removed[report.ID] {
				refused = modelReport(want, report)
			}

			expect(run, "save", store.Report(run.Context(), report), refused)
			got := readReports(run, database, driver)
			expectSame(run, "workers", maps.Equal(got, want), got, want)
		}})
	})
}

func readReports(run *rapid.T, database *sql.DB, driver string) map[string]savedReport {
	const query = "SELECT id,name,report_run,report_sequence FROM workers WHERE removed_at IS NULL"

	rows, err := database.QueryContext(run.Context(), query)
	expect(run, "read", err, nil)

	defer func() { expect(run, "close", rows.Close(), nil) }()

	got := map[string]savedReport{}

	for rows.Next() {
		var (
			identifier string
			saved      savedReport
		)

		err = rows.Scan(&identifier, &saved.name, &saved.pair[0], &saved.pair[1])
		expect(run, "scan", err, nil)

		if driver == postgresDriver {
			identifier, err = typeid.FromUUID("worker", identifier)
			expect(run, "id", err, nil)
		}

		got[identifier] = saved
	}

	expect(run, "rows", rows.Err(), nil)

	return got
}

func modelReport(want map[string]savedReport, report workloads.Report) error {
	before := want[report.ID]
	pair := [2]int{int(report.Run), report.Sequence}

	switch {
	case pair[0] < before.pair[0]:
		return workloads.ErrRunSuperseded
	case slices.Compare(pair[:], before.pair[:]) > 0:
		want[report.ID] = savedReport{name: before.name, pair: pair}
	}

	return nil
}
