// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func TestLogsSQLite(t *testing.T) {
	t.Parallel()

	checkLogs(t, sqliteDatabase(t))
}

func TestLogsPostgres(t *testing.T) {
	t.Parallel()

	checkLogs(t, postgresDatabase(t))
}

func checkLogs(t *testing.T, fresh storetest.Database) {
	t.Helper()

	records := fresh.Open(t)
	sqlDB := storetest.OpenSQL(t, fresh.Driver, fresh.Path)
	ctx := t.Context()

	const (
		instance = "workload_instance_01kc000000e008000000000001"
		workload = "workload_01kc000000e008000000000001"
	)

	key := store.LogKey{InstanceID: instance, Container: "main", Run: 1}
	rowID := func(prefix, identifier string) string {
		t.Helper()

		if fresh.Driver != "pgx" {
			return identifier
		}

		uuid, err := typeid.UUID(prefix, identifier)
		noError(t, err)

		return uuid
	}
	parent := rowID("workload", workload)
	noError(t, storetest.InsertWorkload(ctx, sqlDB, parent, rowID("project", useProject), "", "{}"))
	instanceRow := rowID("workload_instance", instance)
	noError(t, storetest.InsertInstance(ctx, sqlDB, instanceRow, parent, "logs", "[]"))
	noError(t, records.CreateLog(ctx, key, "Whole"))

	checkLogSegments(t, records.Store, key)

	other := key
	other.Run++

	noError(t, records.CreateLog(ctx, other, "Newest"))
	end := store.LogStatus{State: completeLog, EndReason: "NotStarted", Gaps: jsontext.Value("[]")}
	noError(t, records.SaveLog(ctx, other, 0, end, nil))
	wantLog(t, records.Store, other, store.Log{LogStatus: end, Keep: "Newest"})
}

const completeLog = "Complete"

func checkLogSegments(t *testing.T, records *store.Store, key store.LogKey) {
	t.Helper()

	// ACP can pass on a large range of stdout without storing it in this log.
	const gap = `[{"type":"Gap","offset":0,"reason":"PassedOn","size":4294967296,"stderrSize":0,"midLine":[]}]`

	const passed = 1 << 32

	ctx := t.Context()
	open := store.LogStatus{State: "Open", Gaps: jsontext.Value(gap)}
	digest := domain.Digest(nil)
	first := store.LogSegment{
		First: 0, Next: passed + 10, OutputBytes: 10,
		StoredBytes: 100, ObjectName: "one", Digest: digest,
	}
	noError(t, records.SaveLog(ctx, key, 0, open, &first))

	tail := first
	tail.Next, tail.OutputBytes, tail.StoredBytes, tail.ObjectName = passed+20, 20, 120, "two"
	noError(t, records.SaveLog(ctx, key, first.Next, open, &tail))
	err := records.SaveLog(ctx, key, first.Next, open, &tail)
	if !errors.Is(err, store.ErrLogPosition) {
		t.Fatalf("stale write: %v", err)
	}

	next := store.LogSegment{
		First: tail.Next, Next: tail.Next + 4, OutputBytes: 4,
		StoredBytes: 20, ObjectName: "three", Digest: digest,
	}
	invalid := next
	invalid.ObjectName = tail.ObjectName
	oversized := next
	const tooMany = (1 << 20) + 1
	oversized.Next, oversized.OutputBytes = next.First+tooMany, tooMany

	for _, bad := range []store.LogSegment{invalid, oversized} {
		err = records.SaveLog(ctx, key, tail.Next, open, &bad)
		if err == nil {
			t.Fatalf("accepted an invalid segment: %+v", bad)
		}
	}

	wantLog(t, records, key, store.Log{
		LogStatus: open, Keep: "Whole", Bytes: tail.Next, StoredBytes: tail.StoredBytes,
	})

	end := open
	end.State, end.EndReason = completeLog, "Exited"
	noError(t, records.SaveLog(ctx, key, tail.Next, end, &next))

	anotherEnd := end
	anotherEnd.State, anotherEnd.EndReason = "Incomplete", "WorkerLost"
	err = records.SaveLog(ctx, key, next.Next, anotherEnd, nil)
	if !errors.Is(err, store.ErrLogPosition) {
		t.Fatalf("write after End: %v", err)
	}

	parts, err := records.LogSegments(ctx, key)
	noError(t, err)

	if !slices.Equal(parts, []store.LogSegment{tail, next}) {
		t.Fatalf("stored segments: %+v", parts)
	}

	wantLog(t, records, key, store.Log{
		LogStatus:   end,
		Keep:        "Whole",
		Bytes:       next.Next,
		StoredBytes: tail.StoredBytes + next.StoredBytes,
	})
}

func wantLog(t *testing.T, records *store.Store, key store.LogKey, want store.Log) {
	t.Helper()

	got, err := records.Log(t.Context(), key)
	noError(t, err)

	want.Gaps = want.Gaps.Clone()
	noError(t, want.Gaps.Canonicalize())
	noError(t, got.Gaps.Canonicalize())

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stored log: got %+v, want %+v", got, want)
	}
}
