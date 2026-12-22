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

	now := time.Now()

	return workload.Resource{
		ProjectID: typeid.New("project", now),
		Type:      "empty",
		Workload:  workload.NewWorkload(workload.NewID(now), "", spec, 0),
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

	stop, err := registerAgents(srv.conn, &activities.Agents{
		Workloads: &activities.Workloads{Store: store, VMProvider: vmprovidertest.NewFake(0), Leases: nil},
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

type bootProbe struct {
	port.Guest

	health func(context.Context) error
}

func (g bootProbe) Health(ctx context.Context) error { return g.health(ctx) }

type bootProvider struct{ guest port.Guest }

//nolint:ireturn // Implements the provider port.
func (p bootProvider) Launch(context.Context, workload.WorkloadSpec) (port.Guest, error) {
	return p.guest, nil
}

func TestWorkloadBootFailure(t *testing.T) {
	t.Parallel()

	store, err := sqlite.Open(t.Context(), ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var spec workload.WorkloadSpec

	for _, cancelled := range []bool{false, true} {
		guest, err := vmprovidertest.NewFake(0).Launch(t.Context(), spec)
		requireOK(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		probe := bootProbe{Guest: guest, health: func(ctx context.Context) error {
			if cancelled {
				cancel()
			}

			return errors.Join(ctx.Err(), workload.ErrStopped)
		}}
		request := resource()
		a := activities.ResourceWorkloads{Store: store, Provider: bootProvider{guest: probe}}

		if a.CreateWorkload(ctx, request) == nil {
			t.Fatal("boot succeeded")
		}

		cancel()

		got, err := store.ReadWorkload(t.Context(), request.Workload.ID)
		requireOK(t, err)

		if got.Workload.State != workload.Lost ||
			!errors.Is(guest.Health(t.Context()), workload.ErrStopped) {
			t.Fatal("failed workload retained its guest", got)
		}
	}
}
