// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
)

func TestNumberExistingSQLite(t *testing.T) {
	t.Parallel()

	numberExisting(t, sqliteDatabase(t))
}

func TestNumberExistingPostgres(t *testing.T) {
	t.Parallel()

	numberExisting(t, postgresDatabase(t))
}

// before is the module's set without the files from the first one that numbers
// instances.
func before(t *testing.T) fs.FS {
	t.Helper()

	const first = "20261231190001"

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

	old := fresh.OpenSet(t, before(t))
	database := storetest.OpenSQL(t, fresh.Driver, fresh.Path)

	// The IDs are in another order than the times.
	const (
		workload = `INSERT INTO workloads (id, project_id, spec, ttl, phase, revision)
			VALUES ($1, '01900000-0000-7000-8000-000000000001', '{}', 1, 'finished', 1)`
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
