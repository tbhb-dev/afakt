// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func resource() workload.Resource {
	var spec workload.WorkloadSpec

	return workload.Resource{
		ProjectID: typeid.New("project", time.Now()),
		Type:      "empty",
		Workload:  workload.NewWorkload(workload.NewID(time.Now()), "", spec, 0),
		Revision:  0,
	}
}

func TestWorkloadCreate(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var addresses config.Addresses

	srv, err := startTemporal(ctx, addresses)
	requireOK(t, err)

	defer srv.stop()

	vms := vmprovidertest.NewFake(0)
	stop, err := registerAgents(srv.conn, &activities.Agents{
		Workloads: &activities.Workloads{Store: store, VMProvider: vms, Leases: nil},
		Commands:  nil,
	})
	requireOK(t, err)

	defer stop()

	request := resource()
	api := AgentClient{Temporal: srv.conn}
	requireOK(t, api.Create(ctx, request))

	workflowID := "workload/" + request.Workload.ID
	requireOK(t, srv.conn.GetWorkflow(ctx, workflowID, "").Get(ctx, nil))

	got, err := store.ReadWorkload(ctx, request.Workload.ID)
	requireOK(t, err)

	if got.Workload.State != workload.Idle || got.Workload.Generation != 1 {
		t.Fatal(got)
	}

	if api.Create(ctx, request) == nil {
		t.Fatal("duplicate create accepted")
	}

	events := srv.conn.GetWorkflowHistory(ctx, workflowID, "", false, 0)
	recorded := new(history.History)

	for events.HasNext() {
		event, err := events.Next()
		requireOK(t, err)

		recorded.Events = append(recorded.Events, event)
	}

	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(workflow.WorkloadCreate)
	requireOK(t, replayer.ReplayWorkflowHistory(nil, recorded))
}

type bootProbe struct{ port.Guest }

func (bootProbe) Health(context.Context) error { return workload.ErrStopped }

type bootProvider struct {
	guest port.Guest
	err   error
}

//nolint:ireturn // Implements the provider port.
func (p bootProvider) Launch(context.Context, workload.WorkloadSpec) (port.Guest, error) {
	return p.guest, p.err
}

func TestWorkloadBootFailure(t *testing.T) {
	t.Parallel()

	store, err := sqlite.Open(t.Context(), ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	for launchErr, want := range map[error]workload.State{
		nil: workload.Lost, context.Canceled: workload.WorkloadProvisioning,
	} {
		guest, err := vmprovidertest.NewFake(0).Launch(t.Context(), resource().Workload.Spec)
		requireOK(t, err)

		request := resource()
		provider := bootProvider{guest: bootProbe{guest}, err: launchErr}

		if launchErr != nil {
			provider.guest = nil
		}

		a := activities.ResourceWorkloads{Store: store, Provider: provider}

		if a.CreateWorkload(t.Context(), request) == nil {
			t.Fatal("boot succeeded")
		}

		got, err := store.ReadWorkload(t.Context(), request.Workload.ID)
		requireOK(t, err)

		gone := guest != nil && errors.Is(guest.Health(t.Context()), workload.ErrStopped)
		if got.Workload.State != want || gone != (want == workload.Lost) {
			t.Fatal("wrong state for the guest", got, gone)
		}
	}
}
