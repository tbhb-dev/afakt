// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.temporal.io/api/serviceerror"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

// faults injects failures around the fake, and keeps the last guest launched.
type faults struct {
	*vmprovidertest.VMProvider

	dead            bool // The launched guest fails its health check.
	launch, discard error
	launches        int
	guest           port.Guest
	booting         chan struct{} // Non-nil holds Launch until it is cancelled.
}

//nolint:ireturn // Implements the provider port.
func (f *faults) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	f.launches++

	guest, err := f.VMProvider.Launch(ctx, spec)
	f.guest = guest

	if f.booting != nil {
		close(f.booting)
		<-ctx.Done()
	}

	err = errors.Join(err, f.launch, ctx.Err())
	if err != nil {
		return nil, err
	}

	if f.dead {
		return bootProbe{guest}, nil
	}

	return guest, nil
}

func (f *faults) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	return errors.Join(f.discard, f.VMProvider.Discard(ctx, spec))
}

type bootProbe struct{ port.Guest }

func (bootProbe) Health(context.Context) error { return workload.ErrStopped }

func TestWorkloadCreate(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	srv, err := startTemporal(ctx, config.Addresses{})
	requireOK(t, err)

	defer srv.stop()

	for name, test := range map[string]struct {
		provider *faults
		launches int
		want     workload.State
	}{
		"boot":        {&faults{}, 1, workload.Idle},
		"health":      {&faults{dead: true}, 1, workload.Lost},
		"launch":      {&faults{launch: context.DeadlineExceeded}, 3, workload.Lost},
		"unsupported": {&faults{launch: workload.ErrUnsupported}, 1, workload.Lost},
		"cancel":      {&faults{booting: make(chan struct{})}, 1, workload.Lost},
	} {
		provider := test.provider
		provider.VMProvider = vmprovidertest.NewFake(0)
		stop, err := registerAgents(srv.conn, &activities.Agents{
			Workloads: &activities.Workloads{Store: store, VMProvider: provider, Leases: nil},
		})
		requireOK(t, err)

		request := resource()
		api := AgentClient{Temporal: srv.conn}
		requireOK(t, api.Create(ctx, request))

		workflowID := "workload/" + request.Workload.ID
		if provider.booting != nil {
			<-provider.booting
			requireOK(t, srv.conn.CancelWorkflow(ctx, workflowID, ""))
		}

		result := srv.conn.GetWorkflow(ctx, workflowID, "").Get(ctx, nil)

		var started *serviceerror.WorkflowExecutionAlreadyStarted
		if err = api.Create(ctx, request); !errors.As(err, &started) {
			t.Fatal(name, "duplicate create: ", err)
		}

		stop()

		got, err := store.ReadWorkload(ctx, request.Workload.ID)
		requireOK(t, err)

		lost, health := test.want == workload.Lost, provider.guest.Health(ctx)
		if got.Workload.State != test.want || errors.Is(health, workload.ErrStopped) != lost || (result != nil) != lost ||
			provider.launches != test.launches {
			t.Fatal(name, got, health, result, provider.launches)
		}
	}
}

// failingIdle loses the write that records a successful boot.
type failingIdle struct{ port.WorkloadStore }

func (s failingIdle) UpdateWorkloadState(
	ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
) error {
	if next == workload.Idle {
		return context.DeadlineExceeded
	}

	return errors.Join(s.WorkloadStore.UpdateWorkloadState(ctx, owner, from, next, generation))
}

// An attempt that ends after the boot leaves its guest for the next one to adopt.
// An unconfirmed destruction leaves the row releasing.
func TestWorkloadAdoptAndDiscard(t *testing.T) {
	t.Parallel()

	store, err := sqlite.Open(t.Context(), ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	request := resource()
	provider := &faults{VMProvider: vmprovidertest.NewFake(0)}
	first := activities.ResourceWorkloads{Store: failingIdle{store}, Provider: provider}

	if first.CreateWorkload(t.Context(), request) == nil {
		t.Fatal("boot recorded")
	}

	guest := provider.guest

	second := activities.ResourceWorkloads{Store: store, Provider: provider}
	requireOK(t, second.CreateWorkload(t.Context(), request))

	got, err := store.ReadWorkload(t.Context(), request.Workload.ID)
	requireOK(t, err)

	if provider.guest != guest || got.Workload.State != workload.Idle {
		t.Fatal("second guest", got)
	}

	request, provider.discard = resource(), context.DeadlineExceeded
	if first.CreateWorkload(t.Context(), request) == nil || second.DestroyWorkload(t.Context(), request) == nil {
		t.Fatal("unconfirmed destruction accepted")
	}

	got, err = store.ReadWorkload(t.Context(), request.Workload.ID)
	requireOK(t, err)

	if got.Workload.State != workload.Releasing {
		t.Fatal(got)
	}

	provider.discard = nil
	requireOK(t, second.DestroyWorkload(t.Context(), request))
}
