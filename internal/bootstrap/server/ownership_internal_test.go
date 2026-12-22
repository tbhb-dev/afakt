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
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

type leases struct{}

func (leases) RecordLease(context.Context, workload.Lease, workload.Action) error { return nil }

func ownerWorker(store sqlite.Store) *activities.Agents {
	return &activities.Agents{Workloads: &activities.Workloads{
		Store:      store,
		VMProvider: vmprovidertest.NewProcessVMProvider(),
		Leases:     leases{},
	}}
}

// idleRecord stores an idle workload as an earlier server left it.
func idleRecord(t *testing.T, store sqlite.Store) string {
	t.Helper()
	ctx := t.Context()

	var launch execution.AgentLaunch

	launch, err := store.SaveLaunch(ctx, launch)
	requireOK(t, err)

	var record execution.Workload

	record.LaunchIDs = []string{launch.ID}
	record, err = store.SaveWorkload(ctx, record)
	requireOK(t, err)

	launch.WorkloadID = record.ID

	for _, phase := range []execution.Phase{execution.Stopping, execution.Ended} {
		launch.Phase = phase
		launch, err = store.SaveLaunch(ctx, launch)
		requireOK(t, err)
	}

	return record.ID
}

func TestOwnershipRestart(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", t.TempDir())
	ctx := t.Context()
	store, err := openStore(ctx)
	requireOK(t, err)

	workloadID := idleRecord(t, store)

	requireOK(t, store.Close())
	store, err = openStore(ctx)
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{"afakt.workload": workloadID}

	first, second := ownerWorker(store).Workloads, ownerWorker(store).Workloads
	requireOK(t, activities.OpenWorkload(ctx, first, spec, ""))
	requireOK(t, activities.OpenWorkload(ctx, second, spec, ""))

	spec.Labels["afakt.workload"] = "unknown"
	if activities.OpenWorkload(ctx, second, spec, "") == nil {
		t.Fatal("adopted an unmatched supervisor")
	}

	err = first.ReleaseWorkload(ctx, workloadID)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("superseded generation release: %v", err)
	}

	requireOK(t, second.ReleaseWorkload(ctx, workloadID))
	requireOK(t, second.ReleaseWorkload(ctx, workloadID))
}
