// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"pgregory.net/rapid"

	sdkworkflow "go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

const (
	agentAlpha    = "alpha"
	agentBeta     = "beta"
	bootFailure   = "boot"
	cancelRun     = "cancel-run"
	agentDeadline = "deadline"
	agentLost     = "lost"
)

var _ error = (*temporal.TimeoutError)(nil)

var errAgentProbe = errors.New("reply with ready")

func launchFor(target string) workload.AgentLaunch {
	return workload.AgentLaunch{
		LaunchID:    typeid.New("agent_launch", time.Now()),
		Worker:      target,
		Harness:     "claude",
		LLMProfile:  "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt:      "reply with ready",
	}
}

//nolint:ireturn // Retain the SDK handle for the result and recorded history.
func runAgent(
	ctx context.Context, conn client.Client,
	launch workload.AgentLaunch, entry any, limit time.Duration,
) client.WorkflowRun {
	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = "agent-launch/"+launch.LaunchID, workflow.WorkerQueue(launch.Worker)
	opts.WorkflowExecutionTimeout = limit

	run, err := conn.ExecuteWorkflow(ctx, opts, entry, launch)
	if err != nil || run == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	return run
}

func absentWorkload(context.Context, string) (workload.LocalView, error) {
	return workload.LocalView{}, os.ErrNotExist
}

func pollAgent(t *testing.T, conn client.Client, entry any, harness *activities.AgentHarness) {
	t.Helper()

	var opts worker.Options

	opts.MaxHeartbeatThrottleInterval = 50 * time.Millisecond
	registry := worker.New(conn, workflow.WorkerQueue(harness.Worker), opts)
	registry.RegisterWorkflow(entry)
	registry.RegisterActivity(harness)
	check(t, registry.Start())
	t.Cleanup(registry.Stop)
}

//nolint:cyclop // Verify the received result fields and the placement in one fixture.
func TestAgentWorker(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	var opts client.Options

	srv := temporalserver.Start("agent-boottest")
	t.Cleanup(srv.Stop)

	conn := srv.NewClientWithOptions(opts)
	early := launchFor(agentAlpha)
	check(t, (temporalserver.AgentStarter{Client: conn}).Start(ctx, early))

	run := conn.GetWorkflow(ctx, "agent-launch/"+early.LaunchID, "")

	for _, name := range []string{agentAlpha, agentBeta} {
		appRunner := app.Agent{Run: func(
			_ context.Context, _ workload.LocalOptions, argv []string, out, stderr io.Writer,
		) (string, int, error) {
			_, outErr := io.WriteString(out, name)
			_, err := io.WriteString(stderr, argv[len(argv)-1])

			return "workload-" + name, 0, errors.Join(outErr, err)
		}}

		var harness activities.AgentHarness

		harness.Worker, harness.Run, harness.View = name, appRunner.Launch, absentWorkload

		pollAgent(t, srv.GetDefaultClient(), workflow.AgentLauncher, &harness)
	}

	// Submit to both queues in a mixed order before reading. The first launch came before polling.
	wants := []workload.AgentLaunch{early} //nolint:prealloc // There are only seven.
	runs := []client.WorkflowRun{run}      //nolint:prealloc // There are only seven.

	for _, name := range []string{agentBeta, agentBeta, agentAlpha, agentBeta, agentAlpha, agentAlpha} {
		wants = append(wants, launchFor(name))
		runs = append(runs,
			runAgent(ctx, conn, wants[len(runs)], workflow.AgentLauncher, 8*time.Minute))
	}

	for i, item := range runs {
		var got workload.AgentResult

		want, err := wants[i], item.Get(ctx, &got)
		if err != nil || got.LaunchID != want.LaunchID || got.Worker != want.Worker ||
			got.Stdout != want.Worker ||
			got.Stderr != want.Prompt ||
			got.WorkloadID != "workload-"+want.Worker ||
			got.Outcome != agentrun.Succeeded ||
			got.ExitCode == nil ||
			*got.ExitCode != 0 {
			t.Fatalf("agent result: %+v, %v", got, err)
		}
	}

	assertAgentHistory(ctx, t, conn, run)
}

func assertAgentHistory(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
) {
	t.Helper()

	trace := new(history.History)
	filter := enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT
	events := conn.GetWorkflowHistory(ctx, run.GetID(), run.GetRunID(), false, filter)
	count := 0

	for events.HasNext() {
		event, err := events.Next()
		check(t, err)

		trace.Events = append(trace.Events, event)

		if activity := event.GetActivityTaskScheduledEventAttributes(); activity != nil {
			count++

			if activity.GetTaskQueue().GetName() != "agents/alpha" ||
				activity.GetRetryPolicy().GetMaximumAttempts() != 1 ||
				activity.GetStartToCloseTimeout().AsDuration() != 6*time.Minute ||
				activity.GetScheduleToCloseTimeout().AsDuration() != 7*time.Minute ||
				activity.GetHeartbeatTimeout().AsDuration() != time.Minute {
				t.Fatalf("activity options: %v", activity)
			}
		}
	}

	if count != 1 {
		t.Fatalf("scheduled %d activities", count)
	}

	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(workflow.AgentLauncher)
	check(t, replayer.ReplayWorkflowHistory(nil, trace))
}

func TestAgentSingleAttempt(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		mode := rapid.SampledFrom([]string{"invalid", "wrong", bootFailure, agentLost, agentDeadline, cancelRun}).
			Draw(trial, "failure")
		presence := rapid.IntRange(0, 2).Draw(trial, "workload presence")

		synctest.Test(t, func(t *testing.T) { checkAgentAttempt(t, mode, presence) })
	})
}

//nolint:cyclop,funlen,gocognit // Each fault shares the runner and the same safety assertions.
func checkAgentAttempt(t *testing.T, mode string, presence int) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	request := launchFor(agentAlpha)
	lookedUp, calls := "", 0
	probe := mode == agentLost || mode == agentDeadline || mode == cancelRun

	var want workload.AgentResult

	var log bytes.Buffer

	var harness activities.AgentHarness

	want.Outcome, want.Reason = agentrun.Failed, "workload-not-started"
	harness.Worker = agentAlpha
	harness.Log = slog.New(slog.NewTextHandler(&log, nil))
	harness.View = func(checkCtx context.Context, id string) (workload.LocalView, error) {
		check(t, checkCtx.Err())

		lookedUp = id

		return workload.LocalView{}, []error{os.ErrNotExist, nil, errAgentProbe}[presence]
	}

	harness.Run = func(work context.Context, _ workload.AgentLaunch) workload.AgentResult {
		calls++
		result := want
		result.WorkloadID = "workload-test"

		if mode == cancelRun {
			cancel()
		}

		if mode == agentDeadline || mode == cancelRun {
			<-work.Done()
		}

		return result
	}

	switch mode {
	case "invalid":
		request.Prompt, want.Reason = "\x00bad", "invalid-launch"
	case "wrong":
		request.Worker, want.Reason = agentBeta, "wrong-worker"
	case agentLost, cancelRun:
		want.Outcome, want.Reason = agentrun.Lost, "exit-unknown"
	case agentDeadline:
		want.Outcome, want.Reason = agentrun.TimedOut, "time-limit"
	}

	got, err := harness.RunHarness(ctx, request)
	check(t, err)

	if probe && presence != 0 {
		want.Reason += "-workload-may-still-run"
	}

	started := probe || mode == bootFailure
	if got.Worker != agentAlpha || got.LaunchID != request.LaunchID ||
		got.Outcome != want.Outcome ||
		got.Reason != want.Reason ||
		calls > 1 ||
		(calls == 1) != started ||
		(lookedUp != "") != probe ||
		(probe && lookedUp != got.WorkloadID) {
		t.Fatalf("%s: result=%+v calls=%d lookup=%q", mode, got, calls, lookedUp)
	}

	entry := log.String()
	if strings.Contains(entry, request.Prompt) ||
		strings.Contains(entry, "workload remains") != (probe && presence == 1) ||
		strings.Contains(entry, "removal could not be confirmed") != (probe && presence == 2) {
		t.Fatalf("%s, workload %d: %s", mode, presence, entry)
	}
}

func TestAgentTimeouts(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	srv := temporalserver.Start("agent-boottest")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()

	results := temporalserver.AgentStarter{Client: conn}

	var limits sdkworkflow.ActivityOptions

	limits.StartToCloseTimeout, limits.ScheduleToCloseTimeout = 2*time.Second, 4*time.Second
	limits.HeartbeatTimeout = time.Second

	short := func(ctx sdkworkflow.Context, launch workload.AgentLaunch) (workload.AgentResult, error) {
		return workflow.RunAgent(ctx, launch, limits)
	}

	missing := runAgent(ctx, conn, launchFor("missing"), short, time.Second)
	err := missing.Get(ctx, nil)

	if !temporal.IsTimeoutError(err) {
		t.Fatalf("empty workflow queue: %v", err)
	}

	for _, scenario := range []struct {
		name string
		beat time.Duration
		want enums.TimeoutType
	}{
		{"stalled", 100 * time.Millisecond, enums.TIMEOUT_TYPE_START_TO_CLOSE},
		{"silent", 5 * time.Second, enums.TIMEOUT_TYPE_HEARTBEAT},
	} {
		var calls atomic.Int32

		var harness activities.AgentHarness

		release := make(chan struct{})

		harness.Worker, harness.Beat, harness.View = scenario.name, scenario.beat, absentWorkload
		harness.Run = func(context.Context, workload.AgentLaunch) workload.AgentResult {
			calls.Add(1)
			<-release

			return workload.AgentResult{} //nolint:exhaustruct_v5 // The attempt has already expired.
		}

		pollAgent(t, conn, short, &harness)
		t.Cleanup(func() { close(release) })

		run := runAgent(ctx, conn, launchFor(scenario.name), short, 10*time.Second)
		err := run.Get(ctx, nil)

		timeout, ok := errors.AsType[*temporal.TimeoutError](err)
		if !ok || timeout.TimeoutType() != scenario.want || calls.Load() != 1 {
			t.Fatalf("want %v, got %v with %d attempts", scenario.want, err, calls.Load())
		}

		want := agentrun.TimedOut
		if scenario.want == enums.TIMEOUT_TYPE_HEARTBEAT {
			want = agentrun.Lost
		}

		got, err := results.Result(ctx, strings.TrimPrefix(run.GetID(), "agent-launch/"))
		if err != nil || got.Outcome != want || got.ExitCode != nil {
			t.Fatalf("terminal result: %+v, %v", got, err)
		}
	}
}
