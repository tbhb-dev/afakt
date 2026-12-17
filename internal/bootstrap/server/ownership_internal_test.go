// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func ownerWorker(store sqlite.Store) *activities.Agents {
	return &activities.Agents{Store: store, VMProvider: vmprovidertest.NewProcessVMProvider(), Leases: new(guestFixture)}
}

func queueOwner(t *testing.T, a *activities.Agents, key string) execution.AgentLaunch {
	t.Helper()
	ctx := t.Context()
	profile, err := a.Store.SaveProfile(ctx, llm.CredentialProfile{})
	requireOK(t, err)
	var q execution.LaunchRequest
	q.Spec.Account, q.Spec.WorkKey = profile.ID, key
	q, err = a.Store.SaveRequest(ctx, q)
	requireOK(t, err)
	l, err := a.QueueLaunch(ctx, q.ID)
	requireOK(t, err)
	return l
}

func placeOwner(t *testing.T, a *activities.Agents, l execution.AgentLaunch) {
	t.Helper()
	ok, err := a.PlaceLaunch(t.Context(), l.ID)
	requireOK(t, err)
	if !ok {
		t.Fatal("owner lost placement")
	}
}

func TestOwnershipRestart(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)
	defer func() { _ = db.Close() }()
	a := ownerWorker(db)
	l := queueOwner(t, a, "first")
	placeOwner(t, a, l)
	l, err = a.ProvisionWorkload(ctx, l.ID)
	requireOK(t, err)
	b := ownerWorker(db)
	other := queueOwner(t, b, "second")
	ok, err := b.PlaceLaunch(ctx, other.ID)
	requireOK(t, err)
	if ok {
		t.Error("second launch took provisioning slot")
	}
	replay, err := b.QueueLaunch(ctx, l.RequestID)
	requireOK(t, err)
	if replay.ID != l.ID {
		t.Error("request replay changed launch")
	}
	if queueOwner(t, b, "first").Reason != execution.Twin {
		t.Error("work key lost")
	}
	_, err = a.Cleanup(ctx, l.ID, execution.Succeeded, "")
	requireOK(t, err)
	requireOK(t, a.ReleaseWorkload(ctx, l.WorkloadID))
	placeOwner(t, b, other)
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
	return w, err
}

func TestOwnershipStaleRelease(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)
	defer func() { _ = db.Close() }()
	a := ownerWorker(db)
	l := queueOwner(t, a, "first")
	placeOwner(t, a, l)
	l, err = a.ProvisionWorkload(ctx, l.ID)
	requireOK(t, err)
	_, err = a.Cleanup(ctx, l.ID, execution.Succeeded, "")
	requireOK(t, err)
	b := ownerWorker(db)
	next := queueOwner(t, b, "second")
	placeOwner(t, b, next)
	a.Store = delayedIdle{db, func(w execution.Workload) {
		w.LaunchIDs = append(w.LaunchIDs, next.ID)
		w.Workspace.Busy = true
		_, err = db.SaveWorkload(ctx, w)
		requireOK(t, err)
		next.WorkloadID, next.Phase = w.ID, execution.Provisioning
		_, err = db.SaveLaunch(ctx, next)
		requireOK(t, err)
		_, err = b.ProvisionWorkload(ctx, next.ID)
		requireOK(t, err)
	}}
	if a.ReleaseWorkload(ctx, l.WorkloadID) == nil {
		t.Error("stale release accepted after resume")
	}
	_, err = b.Cleanup(ctx, next.ID, execution.Succeeded, "")
	requireOK(t, err)
	requireOK(t, b.ReleaseWorkload(ctx, l.WorkloadID))
}
