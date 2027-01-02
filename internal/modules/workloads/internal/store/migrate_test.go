// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func TestNumberExistingSQLite(t *testing.T) {
	t.Parallel()

	numberExisting(t, sqliteDatabase(t))
}

func TestNumberExistingPostgres(t *testing.T) {
	t.Parallel()

	numberExisting(t, postgresDatabase(t))
}

func TestHoldExistingSQLite(t *testing.T) {
	t.Parallel()

	holdExisting(t, sqliteDatabase(t))
}

func TestHoldExistingPostgres(t *testing.T) {
	t.Parallel()

	holdExisting(t, postgresDatabase(t))
}

// before is the module's set without the files from first on.
func before(t *testing.T, first string) fs.FS {
	t.Helper()

	older := fstest.MapFS{}

	walk := func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path.Base(name) >= first {
			return errors.Join(err)
		}

		data, err := fs.ReadFile(store.Migrations(), name)
		older[name] = &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}

		return errors.Join(err)
	}

	err := fs.WalkDir(store.Migrations(), ".", walk)
	if err != nil {
		t.Fatal(err)
	}

	return older
}

// numbersByID reads the number of each instance, by the last two digits of its ID.
func numbersByID(t *testing.T, database *sql.DB, ids []string) map[string]int64 {
	t.Helper()

	found := map[string]int64{}

	for _, key := range ids {
		var number int64

		err := database.QueryRowContext(t.Context(),
			"SELECT number FROM workload_instances WHERE id=$1", key).Scan(&number)
		if err != nil {
			t.Fatal(err)
		}

		found[key[len(key)-2:]] = number
	}

	return found
}

// The instances that are there get numbers in the order of their creation, apart
// for each workload.
func numberExisting(t *testing.T, fresh storetest.Database) {
	t.Helper()

	old := fresh.OpenSet(t, before(t, "20261231190001"))
	database := storetest.OpenSQL(t, fresh.Driver, fresh.Path)

	// The IDs are in another order than the times.
	const (
		workload = `INSERT INTO workloads (id, project_id, spec, ttl, state, revision)
			VALUES ($1, '01900000-0000-7000-8000-000000000001', '{}', 1, 'waiting', 1)`
		instance = `INSERT INTO workload_instances (id, workload_id, project_id, request_namespace,
			request_key, request_digest, created_at, queued_at, command, is_exclusive, state,
			ended_at, outcome, revision)
			SELECT $1, id, project_id, 'api', $3,
			'0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
			$4, $4, '["true"]', false, 'ended', $4, 'stopped', 1 FROM workloads WHERE id=$2`
		one = "01900000-0000-7000-8000-00000000000a"
		two = "01900000-0000-7000-8000-00000000000b"
	)

	created := map[string]struct{ workload, at string }{
		"01900000-0000-7000-8000-000000000011": {one, "2026-12-03T00:00:00.000000Z"},
		"01900000-0000-7000-8000-000000000012": {one, "2026-12-01T00:00:00.000000Z"},
		"01900000-0000-7000-8000-000000000013": {one, "2026-12-02T00:00:00.000000Z"},
		"01900000-0000-7000-8000-000000000014": {two, "2026-12-04T00:00:00.000000Z"},
	}

	for _, id := range []string{one, two} {
		_, err := database.ExecContext(t.Context(), workload, id)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, key := range slices.Sorted(maps.Keys(created)) {
		row := created[key]

		_, err := database.ExecContext(t.Context(), instance, key, row.workload, key, row.at)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := old.Close()
	if err != nil {
		t.Fatal(err)
	}

	fresh.Open(t)

	got := numbersByID(t, database, slices.Collect(maps.Keys(created)))
	want := map[string]int64{"11": 3, "12": 1, "13": 2, "14": 1}

	if !maps.Equal(got, want) {
		t.Errorf("got the numbers %v, want %v", got, want)
	}
}

func seedHoldExisting(t *testing.T, database *sql.DB, driver string) [5]string {
	t.Helper()

	const (
		aged = "2026-01-01T00:00:00.000000Z"
		sqlC = `INSERT INTO workload_content (id,project_id,object_name,object_nuid,size,digest,
			state,created_at,write_until,available_at) VALUES ($1,$2,$3,'n',4,$4,'available',$5,$5,$5)`
		sqlW = `INSERT INTO workloads (id,project_id,spec,ttl,state,ended_at,revision,
			stdin_workload_content_id) VALUES ($1,$3,'{}',1,'waiting',NULL,1,$4),
			($2,$3,'{}',1,'terminated',$5,1,$6)`
		sqlO = `INSERT INTO workload_outputs (instance_id,stream,complete_size,is_missing)
			VALUES ($1,'stdout',4,false)`
		sqlP = `INSERT INTO workload_output_parts (instance_id,stream,part_offset,size,digest,
			content_id) VALUES ($1,'stdout',0,4,$2,$3)`
		sqlT = `INSERT INTO workload_patches (instance_id,content_id,size,digest) VALUES ($1,$2,4,$3)`
	)

	ctx, digest := t.Context(), domain.Digest([]byte("data"))
	key := func(prefix, id string) string {
		if driver != "pgx" {
			return id
		}

		uuid, err := typeid.UUID(prefix, id)
		noError(t, err)

		return uuid
	}
	run := func(q string, a ...any) { _, err := database.ExecContext(ctx, q, a...); noError(t, err) }

	var cids [5]string

	proj := key("project", useProject)
	openW := key("workload", "workload_01kc000000e008000000000021")
	endedW := key("workload", "workload_01kc000000e008000000000022")
	inst := key("workload_instance", "workload_instance_01kc000000e008000000000023")

	for i, suffix := range [5]string{"31", "32", "33", "34", "35"} {
		cids[i] = key("workload_content", "workload_content_01kc000000e0080000000000"+suffix)
		run(sqlC, cids[i], proj, "o/"+suffix, digest, aged)
	}

	run(sqlW, openW, endedW, proj, cids[0], aged, cids[1])
	noError(t, storetest.InsertInstance(ctx, database, inst, openW, "k", `["true"]`))
	run(sqlO, inst)
	run(sqlP, inst, digest, cids[2])
	run(sqlT, inst, cids[3], digest)

	return cids
}

// Existing output parts, patches, and unended workload inputs get holds from the
// migration so the sweep keeps them, while an ended workload's input and an
// unheld object are swept.
func holdExisting(t *testing.T, fresh storetest.Database) {
	t.Helper()

	ctx := t.Context()
	old := fresh.OpenSet(t, before(t, "20270102014000"))
	database := storetest.OpenSQL(t, fresh.Driver, fresh.Path)
	cids := seedHoldExisting(t, database, fresh.Driver)
	noError(t, old.Close())

	server := fresh.Open(t)

	var deps app.Deps

	deps.Store, deps.Content = server.Store, memoryObjects{}
	service := app.NewContentService(deps, useProject, time.Now)
	noError(t, service.Sweep(ctx))

	present := func(id string) int {
		var count int

		q := "SELECT count(*) FROM workload_content WHERE id=$1"
		noError(t, database.QueryRowContext(ctx, q, id).Scan(&count))

		return count
	}

	for index, want := range [5]int{1, 0, 1, 1, 0} {
		if present(cids[index]) != want {
			t.Errorf("%d: got %d, want %d", index, present(cids[index]), want)
		}
	}

	noError(t, server.InTx(ctx, func(ctx context.Context) error {
		record, err := server.LockWorkload(ctx, "workload_01kc000000e008000000000021")
		if err != nil {
			return err
		}

		record.State, record.EndedAt = workloads.WorkloadTerminated, time.Now()

		return server.SaveWorkload(ctx, record)
	}))
	noError(t, service.Sweep(ctx))

	if present(cids[0]) != 0 {
		t.Error("backfilled workload input hold was not released on end")
	}
}
