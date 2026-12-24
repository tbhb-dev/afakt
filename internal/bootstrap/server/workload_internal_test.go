// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

var _ error = (*serviceerror.WorkflowExecutionAlreadyStarted)(nil)

func resource() workload.Resource {
	var spec workload.WorkloadSpec

	return workload.Resource{
		ProjectID: "project_01kc000000e008000000000001", // The default project.
		Type:      "empty",
		Workload:  workload.NewWorkload(workload.NewID(time.Now()), "", spec, 0),
		Revision:  0,
	}
}

func TestWorkloadReplay(t *testing.T) {
	t.Parallel()

	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(workflow.WorkloadCreate)

	for _, name := range []string{"create", "create-failed"} {
		requireOK(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/"+name+".json"))
	}
}

// faults injects failures around the fake, and keeps the last guest launched.
type faults struct {
	*vmprovidertest.VMProvider //exhaustruct:optional

	health          func() error  //exhaustruct:optional
	launch, discard error         //exhaustruct:optional
	launches        int           //exhaustruct:optional
	guest           port.Guest    //exhaustruct:optional
	booting         chan struct{} //exhaustruct:optional
}

//nolint:ireturn // Implements the provider port.
func (f *faults) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	f.launches++

	guest, err := f.VMProvider.Launch(ctx, spec)
	if err != nil {
		return nil, errors.Join(err)
	}

	f.guest = guest

	if f.booting != nil {
		close(f.booting)
		<-ctx.Done()
	}

	err = errors.Join(f.launch, ctx.Err())
	if err != nil {
		return nil, err
	}

	if f.health != nil {
		return probe{guest, f.health}, nil
	}

	return guest, nil
}

func (f *faults) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	return errors.Join(f.discard, f.VMProvider.Discard(ctx, spec))
}

// probe replaces the guest's health check.
type probe struct {
	port.Guest

	health func() error
}

func (p probe) Health(context.Context) error { return p.health() }

func dead() error { return workload.ErrStopped }

// The table covers each way a create ends. The calls after it cover a retried
// boot and an unconfirmed destruction.
//
//nolint:cyclop,funlen,gocognit // One store and provider serve every outcome.
func TestWorkloadCreate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var addresses config.Addresses

	srv, err := startTemporal(ctx, addresses, "test")
	requireOK(t, err)

	defer srv.stop()

	for name, test := range map[string]struct {
		provider *faults
		kind     string
		launches int
		want     workload.State // Empty means the store refuses the row.
	}{
		"boot":        {&faults{}, "", 1, workload.Idle},
		"health":      {&faults{health: dead}, "", 1, workload.Lost},
		"launch":      {&faults{launch: context.DeadlineExceeded}, "", 3, workload.Lost},
		"unsupported": {&faults{launch: workload.ErrUnsupported}, "", 1, workload.Lost},
		"cancel":      {&faults{booting: make(chan struct{})}, "", 1, workload.Lost},
		"refused row": {&faults{}, "?", 0, ""},
	} {
		test.provider.VMProvider = vmprovidertest.NewFake(0)
		stop, err := registerAgents(srv.conn, store, test.provider)
		requireOK(t, err)

		request := resource()
		request.Type += test.kind

		api := AgentClient{Temporal: srv.conn}
		requireOK(t, api.Create(ctx, request))

		workflowID := "workload/" + request.Workload.ID

		if test.provider.booting != nil {
			<-test.provider.booting

			requireOK(t, srv.conn.CancelWorkflow(ctx, workflowID, ""))
		}

		result := srv.conn.GetWorkflow(ctx, workflowID, "").Get(ctx, nil)

		err = api.Create(ctx, request)
		if _, ok := errors.AsType[*serviceerror.WorkflowExecutionAlreadyStarted](err); !ok {
			t.Fatal(name, "duplicate create: ", err)
		}

		stop()

		got, err := store.ReadWorkload(ctx, request.Workload.ID)
		if test.want == "" && errors.Is(err, sql.ErrNoRows) && result != nil {
			continue
		}

		requireOK(t, err)

		lost, health := test.want == workload.Lost, test.provider.guest.Health(ctx)
		if got.Workload.State != test.want || errors.Is(health, workload.ErrStopped) != lost ||
			(result != nil) != lost ||
			test.provider.launches != test.launches {
			t.Fatal(name, got, health, result, test.provider.launches)
		}
	}

	// A cancel during the health check fails the write of idle after the boot.
	attempt, abandon := context.WithCancel(ctx)
	provider := &faults{VMProvider: vmprovidertest.NewFake(0)}
	provider.health = func() error { abandon(); return nil } //nolint:nlreturn // A one-line probe.
	worker := activities.ResourceWorkloads{Store: store, Provider: provider}
	request := resource()

	if worker.CreateWorkload(attempt, request) == nil {
		t.Fatal("boot recorded")
	}

	guest := provider.guest
	provider.health = nil

	requireOK(t, worker.CreateWorkload(ctx, request))

	if provider.guest != guest {
		t.Fatal("second guest")
	}

	request, provider.health, provider.discard = resource(), dead, context.DeadlineExceeded
	if worker.CreateWorkload(ctx, request) == nil || worker.DestroyWorkload(ctx, request) == nil {
		t.Fatal("unconfirmed destruction accepted")
	}

	got, err := store.ReadWorkload(ctx, request.Workload.ID)
	requireOK(t, err)

	if got.Workload.State != workload.WorkloadTerminating {
		t.Fatal(got)
	}

	provider.discard = nil

	requireOK(t, worker.DestroyWorkload(ctx, request))
}
