// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func ownerWorker(store sqlite.Store) *activities.Agents {
	return &activities.Agents{
		Workloads: &activities.Workloads{
			Store:      store,
			VMProvider: vmprovidertest.NewProcessVMProvider(),
			Leases:     new(guestFixture),
		},
		Commands: new(guestFixture),
	}
}

func queueOwner(t *testing.T, first *activities.Agents, key string) execution.AgentLaunch {
	t.Helper()
	ctx := t.Context()

	var profile llm.CredentialProfile

	profile, err := first.Workloads.Store.SaveProfile(ctx, profile)
	requireOK(t, err)

	var q execution.LaunchRequest

	q.Spec.Account, q.Spec.WorkKey = profile.ID, key
	q, err = first.Workloads.Store.SaveRequest(ctx, q)
	requireOK(t, err)
	launch, err := first.QueueLaunch(ctx, q.ID)
	requireOK(t, err)

	return launch
}

func placeOwner(t *testing.T, first *activities.Agents, launch execution.AgentLaunch) {
	t.Helper()
	ok, err := first.PlaceLaunch(t.Context(), launch.ID)
	requireOK(t, err)

	if !ok {
		t.Fatal("owner lost placement")
	}
}

func TestOwnershipRestart(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", t.TempDir())
	ctx := t.Context()
	store, err := openStore(ctx)
	requireOK(t, err)

	first := ownerWorker(store)
	launch := queueOwner(t, first, "first")
	placeOwner(t, first, launch)
	launch, err = first.Workloads.ProvisionWorkload(ctx, launch.ID)
	requireOK(t, err)

	requireOK(t, store.Close())
	store, err = openStore(ctx)
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	second := ownerWorker(store)

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{"afakt.workload": launch.WorkloadID}
	requireOK(t, activities.OpenWorkload(ctx, second.Workloads, spec, ""))

	spec.Labels["afakt.workload"] = "unknown"
	if activities.OpenWorkload(ctx, second.Workloads, spec, "") == nil {
		t.Fatal("adopted an unmatched supervisor")
	}

	other := queueOwner(t, second, "second")
	ok, err := second.PlaceLaunch(ctx, other.ID)
	requireOK(t, err)

	if ok {
		t.Error("second launch took provisioning slot")
	}

	replay, err := second.QueueLaunch(ctx, launch.RequestID)
	requireOK(t, err)

	if replay.ID != launch.ID {
		t.Error("request replay changed launch")
	}

	if queueOwner(t, second, "first").Reason != execution.Twin {
		t.Error("work key lost")
	}

	_, err = second.Cleanup(ctx, launch.ID, execution.Succeeded, "")
	requireOK(t, err)

	first.Workloads.Store = store

	err = first.Workloads.ReleaseWorkload(ctx, launch.WorkloadID)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("superseded generation release: %v", err)
	}

	requireOK(t, second.Workloads.ReleaseWorkload(ctx, launch.WorkloadID))
	placeOwner(t, second, other)
}

func TestOwnershipReuse(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	worker := ownerWorker(store)
	launch := queueOwner(t, worker, "first")
	placeOwner(t, worker, launch)
	launch, err = worker.Workloads.ProvisionWorkload(ctx, launch.ID)
	requireOK(t, err)

	_, err = worker.Cleanup(ctx, launch.ID, execution.Succeeded, "")
	requireOK(t, err)

	record, err := store.Workload(ctx, launch.WorkloadID)
	requireOK(t, err)

	generation := record.Generation

	next := queueOwner(t, worker, "second")
	placeOwner(t, worker, next)

	// Persist the link to the idle workload before provisioning the next launch.
	record.LaunchIDs = append(record.LaunchIDs, next.ID)
	record.Workspace.Busy = true
	_, err = store.SaveWorkload(ctx, record)
	requireOK(t, err)

	next.WorkloadID, next.Phase = record.ID, execution.Provisioning
	_, err = store.SaveLaunch(ctx, next)
	requireOK(t, err)
	next, err = worker.Workloads.ProvisionWorkload(ctx, next.ID)
	requireOK(t, err)

	record, err = store.Workload(ctx, launch.WorkloadID)
	requireOK(t, err)

	if next.WorkloadID != launch.WorkloadID || record.Generation != generation {
		t.Fatal("second launch changed workload ownership")
	}

	requireOK(t, worker.PrepareWorkspace(ctx, next.ID))
	_, err = worker.Cleanup(ctx, next.ID, execution.Succeeded, "")
	requireOK(t, err)
	requireOK(t, worker.Workloads.ReleaseWorkload(ctx, record.ID))
}

type delayedIdle struct {
	sqlite.Store

	resume func(execution.Workload)
}

func (d delayedIdle) Workload(ctx context.Context, id string) (execution.Workload, error) {
	w, err := d.Store.Workload(ctx, id)
	if err == nil {
		d.resume(w)
	}

	return w, errors.Join(err)
}

func TestOwnershipStaleRelease(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	first := ownerWorker(store)
	launch := queueOwner(t, first, "first")
	placeOwner(t, first, launch)
	launch, err = first.Workloads.ProvisionWorkload(ctx, launch.ID)
	requireOK(t, err)
	_, err = first.Cleanup(ctx, launch.ID, execution.Succeeded, "")
	requireOK(t, err)

	second := ownerWorker(store)
	next := queueOwner(t, second, "second")
	placeOwner(t, second, next)

	first.Workloads.Store = delayedIdle{store, func(record execution.Workload) {
		record.LaunchIDs = append(record.LaunchIDs, next.ID)
		record.Workspace.Busy = true
		_, err = store.SaveWorkload(ctx, record)
		requireOK(t, err)

		next.WorkloadID, next.Phase = record.ID, execution.Provisioning
		_, err = store.SaveLaunch(ctx, next)
		requireOK(t, err)
		_, err = second.Workloads.ProvisionWorkload(ctx, next.ID)
		requireOK(t, err)
	}}
	if first.Workloads.ReleaseWorkload(ctx, launch.WorkloadID) == nil {
		t.Error("stale release accepted after resume")
	}

	_, err = second.Cleanup(ctx, next.ID, execution.Succeeded, "")
	requireOK(t, err)
	requireOK(t, second.Workloads.ReleaseWorkload(ctx, launch.WorkloadID))
}
