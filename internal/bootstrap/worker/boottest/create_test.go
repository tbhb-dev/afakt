// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package boottest_test runs workloads through the use cases and the workflow
// that the worker will serve, with a fake provider and with real guests.
package boottest_test

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

var _ error = (*serviceerror.WorkflowExecutionAlreadyStarted)(nil)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func resource() workload.Resource {
	var spec workload.WorkloadSpec

	return workload.Resource{
		ProjectID: "project_01kc000000e008000000000001", // The default project.
		Type:      "empty",
		Workload:  workload.NewWorkload(workload.NewID(time.Now(), idbytes.New()), "", spec, 0),
		Revision:  0,
	}
}

func TestWorkloadReplay(t *testing.T) {
	t.Parallel()

	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(workflow.WorkloadCreate)

	for _, name := range []string{"create", "create-failed"} {
		check(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/"+name+".json"))
	}
}

// injector injects failures around the fake, and keeps the last guest launched.
type injector struct {
	*vmprovidertest.VMProvider //exhaustruct:optional

	health          func() error  //exhaustruct:optional
	launch, discard error         //exhaustruct:optional
	launches        int           //exhaustruct:optional
	guest           port.Guest    //exhaustruct:optional
	booting         chan struct{} //exhaustruct:optional
}

//nolint:ireturn // Implements the provider port.
func (f *injector) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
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

func (f *injector) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	return errors.Join(f.discard, f.VMProvider.Discard(ctx, spec))
}

// probe replaces the guest's health check.
type probe struct {
	port.Guest

	health func() error
}

func (p probe) Health(context.Context) error { return p.health() }

func dead() error { return workload.ErrStopped }

// register serves the create workflow and its activities on a Temporal worker.
func register(
	t *testing.T, conn client.Client, store port.WorkloadStore, provider port.VMProvider,
) func() {
	t.Helper()

	var opts worker.Options

	// A cancel reaches an activity with its next heartbeat, which the SDK holds back.
	const heartbeat = 10 * time.Second

	opts.MaxHeartbeatThrottleInterval = heartbeat
	registry := worker.New(conn, workflow.AgentQueue, opts)
	registry.RegisterWorkflow(workflow.WorkloadCreate)
	registry.RegisterActivity(&activities.ResourceWorkloads{Store: store, Provider: provider})

	check(t, registry.Start())

	return registry.Stop
}

// start starts the single durable create for the resource's ID.
func start(ctx context.Context, conn client.Client, resource workload.Resource) error {
	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "workload/"+resource.Workload.ID, workflow.AgentQueue
	opts.WorkflowIDReusePolicy = enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE
	opts.WorkflowExecutionErrorWhenAlreadyStarted = true

	_, err := conn.ExecuteWorkflow(ctx, opts, workflow.WorkloadCreate, resource)

	return errors.Join(err)
}

// Liveness: a lost worker, here one whose first attempt never beats or answers,
// still gets another attempt. The heartbeat's limit finds it.
func TestLostWorkerRetried(t *testing.T) {
	t.Parallel()

	// The heartbeat's limit and the wait for a retry, twice over.
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute+10*time.Second)
	defer cancel()

	srv := temporalserver.Start("test")
	defer srv.Stop()

	conn := srv.GetDefaultClient()

	var (
		opts     worker.Options
		name     activity.RegisterOptions
		attempts atomic.Int32
	)

	lost := make(chan struct{})
	registry := worker.New(conn, workflow.AgentQueue, opts)
	registry.RegisterWorkflow(workflow.WorkloadCreate)

	name.Name = "CreateWorkload"
	registry.RegisterActivityWithOptions(func(context.Context, workload.Resource) error {
		if attempts.Add(1) == 1 {
			<-lost
		}

		return nil
	}, name)
	check(t, registry.Start())

	defer registry.Stop()
	defer close(lost) // Before the stop, which would wait for it.

	request := resource()
	check(t, start(ctx, conn, request))
	check(t, conn.GetWorkflow(ctx, "workload/"+request.Workload.ID, "").Get(ctx, nil))

	if got := attempts.Load(); got != 2 {
		t.Fatalf("%d attempts, want 2", got)
	}
}

// The table covers each way a create ends. The calls after it cover a retried
// boot and an unconfirmed destruction.
//
//nolint:cyclop,funlen,gocognit // One store and provider serve every outcome.
func TestWorkloadCreate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	check(t, err)

	defer func() { _ = store.Close() }()

	srv := temporalserver.Start("test")
	defer srv.Stop()

	conn := srv.GetDefaultClient()

	for name, test := range map[string]struct {
		provider *injector
		kind     string
		launches int
		want     workload.State // Empty means the store refuses the row.
	}{
		"boot":        {&injector{}, "", 1, workload.Idle},
		"health":      {&injector{health: dead}, "", 1, workload.Lost},
		"launch":      {&injector{launch: context.DeadlineExceeded}, "", 3, workload.Lost},
		"unsupported": {&injector{launch: workload.ErrUnsupported}, "", 1, workload.Lost},
		"image":       {&injector{launch: workload.ErrImage}, "", 1, workload.Lost},
		"cancel":      {&injector{booting: make(chan struct{})}, "", 1, workload.Lost},
		"refused row": {&injector{}, "?", 0, ""},
	} {
		test.provider.VMProvider = vmprovidertest.NewFake(0)
		stop := register(t, conn, store, test.provider)

		request := resource()
		request.Type += test.kind

		check(t, start(ctx, conn, request))

		workflowID := "workload/" + request.Workload.ID

		if test.provider.booting != nil {
			<-test.provider.booting

			check(t, conn.CancelWorkflow(ctx, workflowID, ""))
		}

		result := conn.GetWorkflow(ctx, workflowID, "").Get(ctx, nil)

		err = start(ctx, conn, request)
		if _, ok := errors.AsType[*serviceerror.WorkflowExecutionAlreadyStarted](err); !ok {
			t.Fatal(name, "duplicate create: ", err)
		}

		stop()

		got, err := store.ReadWorkload(ctx, request.Workload.ID)
		if test.want == "" && errors.Is(err, sql.ErrNoRows) && result != nil {
			continue
		}

		check(t, err)

		lost, health := test.want == workload.Lost, test.provider.guest.Health(ctx)
		if got.Workload.State != test.want || errors.Is(health, workload.ErrStopped) != lost ||
			(result != nil) != lost ||
			test.provider.launches != test.launches {
			t.Fatal(name, got, health, result, test.provider.launches)
		}
	}

	// A cancel during the health check fails the write of idle after the boot.
	attempt, abandon := context.WithCancel(ctx)
	provider := &injector{VMProvider: vmprovidertest.NewFake(0)}
	provider.health = func() error { abandon(); return nil } //nolint:nlreturn // A one-line probe.
	worker := activities.ResourceWorkloads{Store: store, Provider: provider}
	request := resource()

	if worker.CreateWorkload(attempt, request) == nil {
		t.Fatal("boot recorded")
	}

	guest := provider.guest
	provider.health = nil

	check(t, worker.CreateWorkload(ctx, request))

	if provider.guest != guest {
		t.Fatal("second guest")
	}

	request, provider.health, provider.discard = resource(), dead, context.DeadlineExceeded
	if worker.CreateWorkload(ctx, request) == nil || worker.DestroyWorkload(ctx, request) == nil {
		t.Fatal("unconfirmed destruction accepted")
	}

	got, err := store.ReadWorkload(ctx, request.Workload.ID)
	check(t, err)

	if got.Workload.State != workload.WorkloadTerminating {
		t.Fatal(got)
	}

	provider.discard = nil

	check(t, worker.DestroyWorkload(ctx, request))
}
