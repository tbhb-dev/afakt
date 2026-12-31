// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// loaded is a worker w with a claimed instance s of the workload a, and a reserved
// instance r of the workload b.
func loaded(t *testing.T) (*memory, *app.Directory) {
	t.Helper()

	store := oneInstance()
	store.reserve("b", "r", "w")

	_, err := claims(store).Claim(t.Context(), holder())
	if err != nil {
		t.Fatal(err)
	}

	d := app.Deps{Store: store}

	return store, app.NewDirectory(d, "dev", app.NewReportService(d, "dev"))
}

// Safety: a removal loses no workload unless somebody forces it.
func TestRemoveKeepsWorkloads(t *testing.T) {
	t.Parallel()

	store, directory := loaded(t)

	_, err := directory.Remove(t.Context(), "w", "w", 1, false)

	held, refused := errors.AsType[*workloads.HasWorkloadsError](err)
	if !refused || held.Held.Total != 1 || store.rows["w"].Removed ||
		store.instance("s").State != workloads.InstanceClaimed {
		t.Errorf("without force: %v", err)
	}
}

// A forced removal loses a claimed instance, fails one that waits for the worker,
// and marks the workload that the server has there as lost. The other one has
// exited with its instance.
func TestRemoveForced(t *testing.T) {
	t.Parallel()

	store, directory := loaded(t)

	removal, err := directory.Remove(t.Context(), "w", "w", 1, true)
	if err != nil || removal.Name != "w-name" || removal.Lost.Total != 1 ||
		!store.rows["w"].Removed {
		t.Fatalf("forced: %+v, %v", removal, err)
	}

	checkRemoved(t, store)
	assertInOrder(t, store)
}

func checkRemoved(t *testing.T, store *memory) {
	t.Helper()

	claimed, waiting := store.instance("s"), store.instance("r")
	if claimed.Outcome != workloads.OutcomeLost || claimed.Reason != domain.Unconfirmed ||
		waiting.Outcome != workloads.OutcomeFailed || waiting.Reason != domain.NoWorkerFits {
		t.Errorf("starts: %+v and %+v", claimed.Instance, waiting.Instance)
	}

	lost, kept := store.workloads["a"], store.workloads["b"]
	if lost.Phase != workloads.WorkloadLost || lost.Reason != domain.Unconfirmed ||
		lost.EndedAt.IsZero() || kept.Phase != workloads.WorkloadFinished {
		t.Errorf("workloads: %+v and %+v", lost, kept)
	}
}

// Safety: a removal that fails halfway changes nothing.
func TestRemoveFails(t *testing.T) {
	t.Parallel()

	for _, fails := range []string{
		"LockWorkerRevision", "HeldWorkloads", "TouchedWorkloads", callLockWorkload, "LockOpenInstance",
		callSaveInstance, "SaveWorkload", "MarkWorkerRemoved",
	} {
		store, directory := loaded(t)
		store.fail = fails

		_, err := directory.Remove(t.Context(), "w", "w", 1, true)
		if !errors.Is(err, errDown) || store.rows["w"].Removed ||
			store.instance("s").State != workloads.InstanceClaimed ||
			store.workloads["a"].Phase == workloads.WorkloadLost {
			t.Errorf("failing %s: %v", fails, err)
		}
	}
}
