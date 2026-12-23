// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/config"
)

// The first worker of a test is "first". Only it is slow to run a job, so a
// retry elsewhere ends at once.
const first = "first"

const (
	short = "short" // Ends in a few seconds.
	long  = "long"  // Ends only when canceled.
	stuck = "stuck" // Never ends.
)

func testJobs(who string, limit time.Duration) jobs {
	return jobs{limit, time.Second, func(registry worker.Worker) {
		var options activity.RegisterOptions

		options.Name = "Job"
		job := func(ctx context.Context, kind string) (string, error) {
			err := occupy(ctx, who+kind)

			return fmt.Sprintf("%s %d", who, activity.GetInfo(ctx).Attempt), err
		}
		registry.RegisterActivityWithOptions(job, options)
	}}
}

// occupy keeps the first worker on its job.
func occupy(ctx context.Context, job string) error {
	switch job {
	case first + short:
		// ast-grep-ignore: go-testing-024 -- A real job that a real signal interrupts.
		time.Sleep(3 * time.Second)
	case first + long:
		<-ctx.Done()
	case first + stuck:
		select {}
	}

	return context.Cause(ctx) //nolint:wrapcheck // The SDK reads it.
}

// jobWorkflow gives a job so long that only a reported failure retries it soon.
func jobWorkflow(ctx workflow.Context, kind string) (string, error) {
	ctx = workflow.WithTaskQueue(ctx, "compute")
	ctx = workflow.WithStartToCloseTimeout(ctx, time.Hour)

	var result string

	err := workflow.ExecuteActivity(ctx, "Job", kind).Get(ctx, &result)

	return result, err //nolint:wrapcheck // The test reads it.
}

type harness struct {
	conn client.Client
	cfg  config.Config
}

func newHarness(t *testing.T) harness {
	t.Helper()

	server := temporalserver.Start()
	t.Cleanup(server.Stop)

	var cfg config.Config

	cfg.TemporalAddress = server.GetFrontendHostPort()
	cfg.TemporalNamespace = server.GetDefaultNamespace()
	conn := server.GetDefaultClient()

	var options worker.Options

	workflows := worker.New(conn, "workflows", options)
	workflows.RegisterWorkflow(jobWorkflow)

	err := workflows.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(workflows.Stop)

	return harness{conn: conn, cfg: cfg}
}

//nolint:ireturn // The SDK's handle.
func (temporal harness) submit(t *testing.T, kind string) client.WorkflowRun {
	t.Helper()

	var options client.StartWorkflowOptions

	options.TaskQueue = "workflows"

	run, err := temporal.conn.ExecuteWorkflow(t.Context(), options, jobWorkflow, kind)
	if err != nil || run == nil {
		panic(err)
	}

	return run
}

// started waits until a worker has taken the job of a workflow.
func (temporal harness) started(t *testing.T, run client.WorkflowRun) {
	t.Helper()

	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		// ast-grep-ignore: go-testing-024 -- Polls a real server, until the deadline.
		time.Sleep(50 * time.Millisecond)

		id, runID := run.GetID(), run.GetRunID()

		state, err := temporal.conn.DescribeWorkflowExecution(t.Context(), id, runID)
		if err != nil {
			t.Fatal(err)
		}

		for _, pending := range state.GetPendingActivities() {
			if pending.GetLastStartedTime() != nil {
				return
			}
		}
	}

	t.Fatal("no worker took the job")
}

// checkStop stops a worker that has a short and a long job, waits for its end,
// and checks what became of them and of a job queued after the stop.
func (temporal harness) checkStop(t *testing.T, stop, ended func()) {
	t.Helper()

	finishes, retried := temporal.submit(t, short), temporal.submit(t, long)
	temporal.started(t, finishes)
	temporal.started(t, retried)
	stop()
	// ast-grep-ignore: go-testing-024 -- A real server reports no end of polling.
	time.Sleep(time.Second)

	queued := temporal.submit(t, short)

	ended()

	// A second worker, as another host would run.
	other := testJobs("other", time.Minute)

	drain, err := other.take(t.Context(), slog.Default(), temporal.conn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = drain() })
	expect(t, finishes, "first 1")
	expect(t, retried, "other 2")
	expect(t, queued, "other 1")
}

// expect waits far less than a job's timeout for its result.
func expect(t *testing.T, run client.WorkflowRun, want string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	var got string

	err := run.Get(ctx, &got)
	if err != nil || got != want {
		t.Fatalf("job: %q, %v, want %q", got, err, want)
	}
}

func TestStopFinishesAndRetries(t *testing.T) {
	t.Setenv("AFAKT_LINK_ADDRESS", "")

	temporal := newHarness(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	work := testJobs(first, 8*time.Second)

	go func() { done <- run(ctx, slog.New(slog.DiscardHandler), temporal.cfg, work) }()

	temporal.checkStop(t, cancel, func() {
		err := <-done
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestStuckJobLeavesConnectionOpen(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("worker: %w", errStuck)
	closeAfterDrain(&err, func() { t.Fatal("closed a connection while a job still ran") })
}
