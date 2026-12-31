// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/store"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	project    = "project_01kc000000e008000000000001"
	workloadID = "workload_01kc000000e008000000000002"
	startID    = "workload_start_01kc000000e008000000000003"
	workerID   = "worker_01kc000000e008000000000004"
	queue      = "agents-test"
	prompt     = "say ready"
	answer     = "ready\n"
	// deadline is how long a launch of a test may take.
	deadline = 90 * time.Second
)

// ready is a profile that a launch can start with.
type ready struct{}

func (ready) Get(context.Context, string, models.Lookup) (models.View, error) {
	var view models.View

	view.State = models.StateReady

	return view, nil
}

// fakeWorkloads stands in for the module of workloads, and takes the input that the real
// one can't yet. It has one workload, whose worker claimed it claimedAgo ago.
type fakeWorkloads struct {
	refusal    error
	claimedAgo time.Duration

	mu sync.Mutex
	// running keeps the start from ending until a stop, or until it's released.
	running  bool
	stopped  time.Time
	requests []workloads.CreateWorkloadRequest
	input    []byte
	claimed  time.Time
}

func (f *fakeWorkloads) CreateWorkload(
	_ context.Context, request workloads.CreateWorkloadRequest, input []byte,
) (workloads.WorkloadRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var record workloads.WorkloadRecord

	if f.refusal != nil {
		return record, f.refusal
	}

	f.requests = append(f.requests, request)
	f.input = slices.Clone(input)
	f.claimed = time.Now().Add(-f.claimedAgo)
	record.ID, record.FirstStartID = workloadID, startID

	return record, nil
}

func (f *fakeWorkloads) GetStart(context.Context, string, string) (workloads.Start, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var start workloads.Start

	start.ID, start.WorkloadID, start.WorkerID = startID, workloadID, workerID
	start.ClaimedAt, start.State = f.claimed, workloads.StartClaimed

	switch {
	case !f.stopped.IsZero():
		start.State, start.Outcome = workloads.StartEnded, workloads.OutcomeStopped
		start.StopRequestedAt = f.stopped
	case !f.running:
		start.State, start.Outcome = workloads.StartEnded, workloads.OutcomeSucceeded
		start.ExitCode = new(0)
	}

	return start, nil
}

func (f *fakeWorkloads) ReadOutput(
	_ context.Context, query workloads.OutputQuery,
) (workloads.OutputSlice, error) {
	whole := ""
	if query.Stream == workloads.Stdout {
		whole = answer
	}

	return workloads.OutputSlice{
		Data: []byte(whole[query.Offset:]), End: int64(len(whole)), State: workloads.StreamComplete,
	}, nil
}

func (f *fakeWorkloads) StopStart(context.Context, string, string, time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stopped = time.Now()

	return nil
}

func (f *fakeWorkloads) release() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.running = false
}

func (f *fakeWorkloads) seen() ([]workloads.CreateWorkloadRequest, []byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.requests), slices.Clone(f.input), !f.stopped.IsZero()
}

// server is the module on a database of its own, with an embedded Temporal.
type server struct {
	module   *afaktserver.Module
	db       *database.DB
	temporal temporalserver.Running
}

func open(t *testing.T, work *fakeWorkloads) server {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	db := sqlitetest.Open(t, afaktserver.Migrations())

	temporal, err := temporalserver.Open(t.Context(), "", "", "test", t.TempDir(), log)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(temporal.Stop)

	module, err := afaktserver.New(afaktserver.Deps{
		DB: db.For("agents"), Temporal: temporal.Client, TaskQueue: queue, Profiles: ready{},
		Workloads: work, ProjectID: project, Log: log,
	})
	if err != nil {
		panic(err)
	}

	return server{module: module, db: db, temporal: temporal}
}

// startWorker runs the module's workflow until the returned function, which cancels
// running activities as a stop of the server does.
func (srv server) startWorker(t *testing.T) func() {
	t.Helper()

	activities, cancel := context.WithCancel(context.Background())

	var options worker.Options

	options.BackgroundActivityContext, options.WorkerStopTimeout = activities, 10*time.Second

	made := worker.New(srv.temporal.Client, queue, options)
	srv.module.RegisterTemporal(made)

	err := made.Start()
	if err != nil {
		cancel()
		t.Fatal(err)
	}

	stop := sync.OnceFunc(func() {
		cancel()
		made.Stop()
	})
	t.Cleanup(stop)

	return stop
}

func launch() agents.Launch {
	return agents.Launch{
		Harness: agents.Claude, LLMProfile: "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: prompt, TimeLimitSeconds: 0,
	}
}

func (srv server) submit(t *testing.T) string {
	t.Helper()

	launchID, err := srv.module.Submit(t.Context(), launch())
	if err != nil {
		t.Fatal(err)
	}

	return launchID
}

// await reads the launch's result until it has one.
func (srv server) await(t *testing.T, launchID string) agents.Result {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()

	for {
		result, err := srv.module.Result(ctx, launchID)

		switch {
		case err == nil:
			return result
		case !errors.Is(err, agents.ErrLaunchPending):
			t.Fatalf("read the result: %v", err)
		}
	}
}

// A submitted launch runs in a workload, and its result says that it succeeded.
func TestWholeLaunch(t *testing.T) {
	t.Parallel()

	work := new(fakeWorkloads)
	srv := open(t, work)
	srv.startWorker(t)

	launchID := srv.submit(t)
	result := srv.await(t, launchID)

	code := 0
	if result.ExitCode == nil || *result.ExitCode != code || result.Outcome != agents.Succeeded ||
		result.Stdout != answer || result.Reason != "" || result.Worker != workerID ||
		result.WorkloadID != workloadID || result.LaunchID != launchID {
		t.Errorf("result %+v", result)
	}

	requests, input, stopped := work.seen()
	if len(requests) != 1 || requests[0].RequestKey != launchID || string(input) != prompt ||
		stopped {
		t.Fatalf("workloads got %+v, input %q, stopped %t", requests, input, stopped)

		return // nilaway doesn't see that t.Fatalf ends the test.
	}

	spec := requests[0].Spec
	if len(spec.Containers) != 1 {
		t.Fatalf("spec %+v", spec)

		return
	}

	if spec.LLMProfile != "claude-code:primary" || spec.Resources.VCPUs != 4 ||
		spec.Containers[0].Image != workloads.PrivateImage+"@"+launch().ImageDigest ||
		strings.Contains(strings.Join(spec.Containers[0].Command, " "), prompt) {
		t.Errorf("spec %+v", spec)
	}
}

// A workload that workloads refuses ends the launch as failed.
func TestRefusedLaunch(t *testing.T) {
	t.Parallel()

	for reason, refusal := range map[string]error{
		"workload-not-started":       workloads.ErrInvalidWorkload,
		"workload-input-unsupported": agents.ErrWorkloadInputUnsupported,
	} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()

			srv := open(t, &fakeWorkloads{refusal: refusal})
			srv.startWorker(t)

			result := srv.await(t, srv.submit(t))
			if result.Outcome != agents.Failed || result.Reason != reason ||
				result.WorkloadID != "" || result.ExitCode != nil {
				t.Errorf("result %+v", result)
			}
		})
	}
}

// The server stops a workload whose work's time is over.
func TestOvertimeLaunch(t *testing.T) {
	t.Parallel()

	work := &fakeWorkloads{claimedAgo: time.Hour, running: true}
	srv := open(t, work)
	srv.startWorker(t)

	result := srv.await(t, srv.submit(t))
	if result.Outcome != agents.TimedOut || result.Reason != "time-limit" {
		t.Errorf("result %+v", result)
	}

	_, _, stopped := work.seen()
	if !stopped {
		t.Error("nothing stopped the start")
	}
}

// Liveness: a launch that was recorded without a workflow gets one from the sweep.
func TestSweptLaunch(t *testing.T) {
	t.Parallel()

	srv := open(t, new(fakeWorkloads))
	srv.startWorker(t)

	left := launch()
	left.LaunchID, left.TimeLimitSeconds = "agent_launch_01kc000000e008000000000005", 60

	err := store.New(srv.db.For("agents")).InsertLaunch(t.Context(), agents.LaunchRecord{
		ProjectID: project, Launch: left, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)

	go func() { ran <- srv.module.Run(ctx) }()

	result := srv.await(t, left.LaunchID)
	if result.Outcome != agents.Succeeded {
		t.Errorf("result %+v", result)
	}

	cancel()

	err = <-ran
	if err != nil {
		t.Error(err)
	}
}

// Liveness: a launch goes on after a restart of the server's worker, and gets no second
// workload.
func TestLaunchAfterRestart(t *testing.T) {
	t.Parallel()

	work := &fakeWorkloads{running: true}
	srv := open(t, work)
	stop := srv.startWorker(t)

	launchID := srv.submit(t)

	_, err := srv.module.Result(t.Context(), launchID)
	if !errors.Is(err, agents.ErrLaunchPending) {
		t.Fatalf("a running launch: %v", err)
	}

	stop()
	work.release()
	srv.startWorker(t)

	result := srv.await(t, launchID)
	if requests, _, _ := work.seen(); result.Outcome != agents.Succeeded || len(requests) != 1 {
		t.Errorf("result %+v after %d creates", result, len(requests))
	}
}
