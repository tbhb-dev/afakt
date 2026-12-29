// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"strings"
	"testing"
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
	if query == SQLiteWorkerColumns {
		identifier, flag, count, labels, instant = text, "integer", "integer", text, text
		now = "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')"
	}

	want := map[string]string{
		"id": identifier, "created_at": instant + "=" + now, "updated_at": instant + "=" + now,
		"revision": count, "name": text, "is_unschedulable": flag, "user_labels": labels,
		"os": text, "architecture": text, "hypervisor": text, "version": text,
		"worker_not_ready_reason": text, "is_ready": flag, "ready_reason": text,
		"ready_since_at": instant, "reported_at": instant, "removed_at": instant,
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

		if kind != want[name] || nullable != (name == "removed_at") {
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
	overhead_memory_bytes report_run report_sequence`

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
			architecture, hypervisor, version, worker_not_ready_reason, is_ready, ready_reason,
			ready_since_at, reported_at) VALUES ($1, $2, 1, false, '{}', 'linux', 'amd64', '',
			'dev', '', true, '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`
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
		"ready_reason": strings.Repeat("x", reasonLimit+1),
	}

	duplicate := "workers_name_key"

	if columns == SQLiteWorkerColumns {
		bad["is_ready"], bad["is_unschedulable"] = 2, 2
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
