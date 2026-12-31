// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"crypto"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func (suite *joining) remove(t *testing.T, id string) {
	t.Helper()

	_, err := suite.first.RemoveWorker(t.Context(), id, 1, false)
	must(t, err)
}

func (suite *joining) wantKey(t *testing.T, workerID string, want crypto.PublicKey, refused error) {
	t.Helper()

	got, err := suite.joins.Key(t.Context(), workerID)
	if refused != nil {
		wantError(t, err, refused)
	} else {
		must(t, err)
	}

	if (want == nil) != (got == nil) || want != nil && !sameKey(want, got) {
		t.Errorf("got the key %v of %s, want %v", got, workerID, want)
	}
}

func sameKey(a, b crypto.PublicKey) bool {
	equaler, ok := a.(interface {
		Equal(other crypto.PublicKey) bool
	})

	return ok && equaler.Equal(b)
}

func removedWorker(t *testing.T, suite *joining) {
	t.Helper()

	key := suite.newKey(t)
	token := suite.token(t)
	old := suite.join(t, joinRequest(token.ID, key, "studio"))

	suite.wantKey(t, old.ID, key, nil)
	suite.remove(t, old.ID)
	suite.wantKey(t, old.ID, nil, workloads.ErrRemoved)

	// Its token is used, so it gives nothing, although it hasn't ended.
	suite.refused(t, joinRequest(token.ID, key, "studio"), workloads.ErrRemoved)

	back := suite.join(t, joinRequest(suite.token(t).ID, key, "studio"))
	if back.ID == old.ID {
		t.Error("a removed worker came back with its ID")
	}

	suite.wantKey(t, back.ID, key, nil)
	suite.wantKey(t, old.ID, nil, workloads.ErrRemoved)

	// Now one row of the key is live, and one removed.
	if again := suite.join(t, joinRequest(suite.token(t).ID, key, "studio")); again.ID != back.ID {
		t.Errorf("got %s, want %s", again.ID, back.ID)
	}

	suite.wantKey(
		t,
		typeid.New("worker", suite.clock.now(), [10]byte{1}),
		nil,
		workloads.ErrWorkerNotFound,
	)
	suite.wantKey(t, "none", nil, workloads.ErrWorkerNotFound)
}

func noTakeover(t *testing.T, suite *joining) {
	t.Helper()

	ctx := t.Context()
	key := suite.newKey(t)
	live := suite.join(t, joinRequest(suite.token(t).ID, key, "studio"))

	other := joinRequest(suite.token(t).ID, suite.newKey(t), "studio")
	other.Version, other.OS, other.Architecture, other.Hypervisor = "v9", testOS, testArch, "kvm"
	suite.refused(t, other, workloads.ErrNameInUse)

	got, err := suite.first.ReadWorker(ctx, live.ID)
	must(t, err)

	if got.Name != live.Name || got.Version != live.Version || got.OS != live.OS ||
		!got.ReportedAt.Equal(live.ReportedAt) || suite.count(t, allWorkers) != 1 {
		t.Errorf("another key changed %+v to %+v", live, got)
	}

	suite.wantKey(t, live.ID, key, nil)
}

// newWorker checks that a worker without a report gets nothing.
func newWorker(t *testing.T, suite *joining) {
	t.Helper()

	worker := suite.join(t, joinRequest(suite.token(t).ID, suite.newKey(t), "studio"))
	none := workloads.WorkerResources{CPUs: 0, MemoryBytes: 0, Workloads: 0}

	if worker.Capacity != none || worker.Allocatable != none || worker.Version != serverVersion ||
		worker.OS != macOS || worker.Architecture != macArch || worker.Hypervisor != "vz" ||
		worker.IsolationLevel != "" {
		t.Errorf("got the worker %+v", worker)
	}

	got := worker.ConditionAt(worker.ReportedAt, serverVersion)
	if got != (workloads.Condition{Status: workloads.ReadyFalse, Reason: workloads.NoReports}) {
		t.Errorf("got the condition %+v", got)
	}

	_, err := suite.first.reports.CreateWorkload(t.Context(), createRequest("waiting"))
	must(t, err)

	reserved, err := suite.first.reports.ReserveNext(t.Context(), worker.ID)
	must(t, err)

	if reserved {
		t.Error("a worker without a report got a start")
	}

	joinedReport(t, suite, worker.ID)
}

// joinedReport checks that a joined worker's report finds its row, and keeps its key.
func joinedReport(t *testing.T, suite *joining, workerID string) {
	t.Helper()

	ctx := t.Context()
	key, err := suite.joins.Key(ctx, workerID)
	must(t, err)

	report := sample(workerID, "studio")
	report.Version, report.Complete, report.NotReadyReason = serverVersion, true, ""
	must(t, suite.first.SaveWorkerReport(ctx, report))

	reported, err := suite.first.ReadWorker(ctx, workerID)
	must(t, err)

	const reservedInstances = "SELECT count(*) FROM workload_instances WHERE state='reserved'"
	if reported.Allocatable != report.Allocatable || suite.count(t, allWorkers) != 1 ||
		suite.count(t, reservedInstances) != 1 {
		t.Errorf("after its first report, got %+v", reported)
	}

	suite.wantKey(t, workerID, key, nil)
	levelFollowsReports(t, suite, report)

	_, err = suite.first.RemoveWorker(ctx, workerID, 1, true)
	must(t, err)

	// Above each number that levelFollowsReports has used.
	report.Sequence += 10
	wantError(t, suite.first.SaveWorkerReport(ctx, report), workloads.ErrRemoved)
}

// levelFollowsReports checks that the row has the isolation level of the latest
// report, which was saved last, and of each next one.
func levelFollowsReports(t *testing.T, suite *joining, report workloads.Report) {
	t.Helper()

	ctx := t.Context()

	for _, level := range []string{report.IsolationLevel, "another level", ""} {
		report.Sequence++
		report.IsolationLevel = level
		must(t, suite.first.SaveWorkerReport(ctx, report))

		got, err := suite.first.ReadWorker(ctx, report.ID)
		must(t, err)

		if got.IsolationLevel != level {
			t.Errorf("after a report with the level %q, the worker has %q",
				level, got.IsolationLevel)
		}
	}
}
