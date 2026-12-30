// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	useProject  = "project_01kc000000e008000000000001"
	useWorkload = "workload_01kc000000e008000000000002"
	useStart    = "workload_start_01kc000000e008000000000003"
	useWorker   = "worker_01kc000000e008000000000004"
)

// memoryObjects is an object store in memory.
type memoryObjects map[string][]byte

func (m memoryObjects) Put(_ context.Context, name string, data []byte) (string, error) {
	m[name] = bytes.Clone(data)

	return "1", nil
}

func (m memoryObjects) Get(_ context.Context, name, _ string, _ int64) ([]byte, error) {
	return m[name], nil
}

func (memoryObjects) Remove(context.Context, string, string) error { return nil }

func (memoryObjects) RemoveLeftovers(context.Context, string, time.Time, app.Recorded) error {
	return nil
}

// reservedOn opens a database with a worker and a start that's reserved for it.
func reservedOn(t *testing.T) (*storetest.Server, workloads.Report) {
	t.Helper()

	ctx, path := t.Context(), sqlitetest.Path(t)

	opened, err := sqlite.Open(ctx, path, store.Migrations())
	noError(t, err)
	t.Cleanup(func() { _ = opened.Close() })

	server := storetest.NewServer(opened)

	var report workloads.Report

	report.ID, report.Name, report.Version = useWorker, "studio", "test"
	report.OS, report.Architecture, report.Run, report.Sequence = "linux", "amd64", 1, 1
	noError(t, server.SaveWorkerReport(ctx, report))

	database := storetest.OpenSQL(t, "sqlite", path+"?_pragma=busy_timeout(5000)")
	noError(t, storetest.InsertWorkload(ctx, database, useWorkload, useProject, "demo", "{}"))
	noError(t, storetest.InsertStart(ctx, database, useStart, useWorkload, "key", `["claude"]`))

	// The scheduler, which reserves a start, is another part of the module.
	_, err = database.ExecContext(ctx, `UPDATE workload_starts SET state='reserved', worker_id=$2,
		reservation_no=1, reserved_at=created_at WHERE id=$1`, useStart, useWorker)
	noError(t, err)

	return server, report
}

func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// TestOrdinaryUse follows one start: a worker claims it, somebody reads its
// output, stops it, and the worker confirms the end.
func TestOrdinaryUse(t *testing.T) {
	t.Parallel()

	server, report := reservedOn(t)
	claim := workloads.Claim{StartID: useStart, WorkerID: useWorker, Run: 1, Reservation: 1}

	answer, err := server.ReportAnswer(t.Context(), report)
	noError(t, err)

	want := workloads.Offer{StartID: useStart, Reservation: 1}
	if len(answer.Reserved) != 1 || answer.Reserved[0] != want {
		t.Fatalf("got the reservations %+v", answer.Reserved)
	}

	_, err = server.Claim(t.Context(), claim)
	noError(t, err)

	record, err := server.Record(t.Context(), useProject, useWorkload)
	noError(t, err)
	t.Logf("claimed: workload %s is %s", record.Name, record.State)

	size := writeAndRead(t, server)

	_, err = server.StopStart(t.Context(), useProject, useWorkload, useStart, time.Second)
	noError(t, err)

	answer, err = server.ReportAnswer(t.Context(), report)
	noError(t, err)

	if len(answer.Stops) != 1 {
		t.Fatalf("got the stops %+v", answer.Stops)
	}

	t.Logf("stopped: the worker is told %q", answer.Stops[0].Reason)
	noError(t, server.ConfirmEnd(t.Context(), workloads.EndReport{
		Claim: claim, CreationMarker: true,
		Result: workloads.Result{
			ExitCode: nil, Reason: workloads.StoppedReason,
			StartedAt: time.Time{}, FinishedAt: time.Time{},
			Stdout: workloads.ResultStream{Size: size, Missing: false},
			Stderr: workloads.ResultStream{Size: 0, Missing: false},
		},
	}))

	ended, err := server.ReadStart(t.Context(), useProject, useWorkload, useStart)
	noError(t, err)
	t.Logf("ended: %s, stdout %s", ended.Outcome, ended.Stdout.State())

	if ended.Outcome != workloads.OutcomeStopped || ended.OutputMissing {
		t.Errorf("got %+v", ended)
	}
}

// writeAndRead sends the claimed start's output as its worker does, and reads it
// as the workload's owner does.
func writeAndRead(t *testing.T, server *storetest.Server) int64 {
	t.Helper()

	var deps app.Deps

	deps.Store, deps.Content = server.Store, memoryObjects{}
	content := app.NewContentService(deps, useProject, time.Now)
	data := []byte("hello from the workload\n")

	_, err := content.StoreOutput(t.Context(), workloads.OutputPart{
		StartID: useStart, WorkerID: useWorker, Run: 1, Reservation: 1,
		Stream: workloads.Stdout, Offset: 0, Size: 0, Digest: domain.Digest(data),
	}, bytes.NewReader(data))
	noError(t, err)

	read, err := content.ReadOutput(t.Context(), workloads.OutputQuery{
		ProjectID: useProject, WorkloadID: useWorkload, StartID: useStart,
		Stream: workloads.Stdout, Offset: 0, Size: 1024,
	})
	noError(t, err)

	if !bytes.Equal(read.Data, data) {
		t.Errorf("read %q", read.Data)
	}

	t.Logf("output: %q", read.Data)

	return int64(len(data))
}
