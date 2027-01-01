// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"encoding/json/jsontext"
	"errors"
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

func checkLogs(t *testing.T, db storetest.Database) {
	t.Helper()

	records := db.Open(t)
	sqlDB := storetest.OpenSQL(t, db.Driver, db.Path)
	ctx := t.Context()

	const (
		instance = "workload_instance_01kc000000e008000000000001"
		workload = "workload_01kc000000e008000000000001"
	)

	key := store.LogKey{InstanceID: instance, Container: "main", Run: 1}
	rowID := func(prefix, id string) string {
		t.Helper()
		if db.Driver != "pgx" {
			return id
		}

		uuid, err := typeid.UUID(prefix, id)
		noError(t, err)

		return uuid
	}
	parent := rowID("workload", workload)
	noError(t, storetest.InsertWorkload(ctx, sqlDB, parent, rowID("project", useProject), "", "{}"))
	noError(t, storetest.InsertInstance(ctx, sqlDB, rowID("workload_instance", instance), parent, "logs", "[]"))
	noError(t, records.CreateLog(ctx, key, "Whole"))

	checkLogSegments(t, records.Store, key)

	other := key
	other.Run++

	noError(t, records.CreateLog(ctx, other, "Newest"))
	noError(t, records.SaveLog(ctx, other, 0, store.LogStatus{
		State: "Complete", EndReason: "NotStarted", LeftRunning: false, Gaps: nil,
	}, nil))

	log, err := records.Log(ctx, other)
	noError(t, err)
	if log.State != "Complete" || log.EndReason != "NotStarted" || log.Bytes != 0 || log.StoredBytes != 0 {
		t.Fatalf("second run: %+v", log)
	}
}

func checkLogSegments(t *testing.T, records *store.Store, key store.LogKey) {
	t.Helper()

	// ACP can pass on a large range of stdout without storing it in this log.
	const gap = `[{"type":"Gap","offset":0,"reason":"PassedOn","size":4294967296,"stderrSize":0,"midLine":[]}]`
	const passed = 1 << 32

	ctx := t.Context()
	open := store.LogStatus{State: "Open", EndReason: "", LeftRunning: false, Gaps: jsontext.Value(gap)}
	first := store.LogSegment{
		First: 0, Next: passed + 10, OutputBytes: 10, StoredBytes: 100, ObjectName: "one", Digest: domain.Digest(nil),
	}
	noError(t, records.SaveLog(ctx, key, 0, open, &first))

	tail := first
	tail.Next, tail.OutputBytes, tail.StoredBytes, tail.ObjectName = passed+20, 20, 120, "two"
	noError(t, records.SaveLog(ctx, key, first.Next, open, &tail))
	if err := records.SaveLog(ctx, key, first.Next, open, &tail); !errors.Is(err, store.ErrLogPosition) {
		t.Fatalf("stale write: %v", err)
	}

	next := store.LogSegment{
		First: tail.Next, Next: tail.Next + 4, OutputBytes: 4, StoredBytes: 20, ObjectName: "three", Digest: first.Digest,
	}
	invalid := next
	invalid.ObjectName = tail.ObjectName
	oversized := next
	oversized.Next, oversized.OutputBytes = next.First+1<<20+1, 1<<20+1
	for _, bad := range []store.LogSegment{invalid, oversized} {
		if err := records.SaveLog(ctx, key, tail.Next, open, &bad); err == nil {
			t.Fatalf("accepted an invalid segment: %+v", bad)
		}
	}

	log, err := records.Log(ctx, key)
	noError(t, err)
	if log.Bytes != tail.Next || log.StoredBytes != tail.StoredBytes {
		t.Fatalf("failed segment advanced the log: %+v", log)
	}

	end := open
	end.State, end.EndReason = "Complete", "Exited"
	noError(t, records.SaveLog(ctx, key, tail.Next, end, &next))

	anotherEnd := end
	anotherEnd.State, anotherEnd.EndReason = "Incomplete", "WorkerLost"
	if err := records.SaveLog(ctx, key, next.Next, anotherEnd, nil); !errors.Is(err, store.ErrLogPosition) {
		t.Fatalf("write after End: %v", err)
	}

	parts, err := records.LogSegments(ctx, key)
	noError(t, err)
	if !slices.Equal(parts, []store.LogSegment{tail, next}) {
		t.Fatalf("stored segments: %+v", parts)
	}

	log, err = records.Log(ctx, key)
	noError(t, err)
	expectedGaps := jsontext.Value(gap)
	noError(t, expectedGaps.Canonicalize())
	noError(t, log.Gaps.Canonicalize())
	if log.Keep != "Whole" || log.Bytes != next.Next || log.StoredBytes != tail.StoredBytes+next.StoredBytes ||
		log.State != end.State || log.EndReason != end.EndReason || string(log.Gaps) != string(expectedGaps) {
		t.Fatalf("stored log: %+v", log)
	}
}
