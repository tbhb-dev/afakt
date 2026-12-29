// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package servertest_test runs a worker's agent launches through a Temporal server.
package servertest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	app "go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/idbytes"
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
	exitUnknown   = "exit-unknown"
	invalidLaunch = "invalid-launch"
	slotCancel    = "slot-cancel"
	timeLimit     = "time-limit"
)

var _ error = (*temporal.TimeoutError)(nil)

var errAgentProbe = errors.New("reply with ready")

// startTemporal is a Temporal in memory for one test, which stops it.
func startTemporal(t *testing.T, version string) *temporalserver.Server {
	t.Helper()

	srv, err := temporalserver.Start(t.Context(), version, "", slog.New(slog.DiscardHandler))
	if err != nil || srv == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(srv.Stop)

	return srv
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func launchFor(target string) agent.Launch {
	return agent.Launch{
		LaunchID:    typeid.New("agent_launch", time.Now(), idbytes.New()),
		Worker:      target,
		Harness:     "claude",
		LLMProfile:  "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt:      "reply with ready",

		TimeLimitSeconds: agent.DefaultTimeLimit,
	}
}

//nolint:ireturn // Retain the SDK handle for the result and recorded history.
func runAgent(
	ctx context.Context, conn client.Client,
	launch agent.Launch, entry any, limit time.Duration,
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

func pollAgent(
	t *testing.T, conn client.Client, entry any, harness *activities.AgentHarness,
	fatal chan<- error, cancel context.CancelFunc, wait func(context.Context) error,
) func() {
	t.Helper()

	opts, err := temporalworker.AgentWorkerOptions(fatal, cancel, wait)
	check(t, err)

	opts.MaxHeartbeatThrottleInterval = 50 * time.Millisecond
	registry := worker.New(conn, workflow.WorkerQueue(harness.Worker), opts)
	registry.RegisterWorkflow(entry)
	registry.RegisterActivity(harness)
	check(t, registry.Start())
	t.Cleanup(registry.Stop)

	return registry.Stop
}

func noSlotWait(context.Context) error { return nil }

//nolint:cyclop // Verify the received result fields and the placement in one fixture.
func TestAgentWorker(t *testing.T) {
	t.Parallel()

	ctx := t.Context() // A slow machine can take minutes, so only the whole test run has a limit.

	srv := startTemporal(t, "agent-boottest")

	conn := srv.Client
	early := launchFor(agentAlpha)
	early.Prompt = strings.Repeat("\x01", 256<<10) // Six bytes for each in the history.
	// The server's execution timeout cuts no activity timeout.
	check(t, (temporalserver.AgentStarter{Client: conn}).Start(ctx, early))
	run := conn.GetWorkflow(ctx, "agent-launch/"+early.LaunchID, "")

	for _, name := range []string{agentAlpha, agentBeta} {
		var busy atomic.Int32

		appRunner := app.Runner{Run: func(
			_ context.Context, opts workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker, _ []string,
			stdin io.Reader, out, stderr io.Writer,
		) (string, int, error) {
			if busy.Add(1) > 1 || opts.Worker != name {
				t.Errorf("concurrent launch or unexpected worker %q (want %q)", opts.Worker, name)
			}
			defer busy.Add(-1)

			time.Sleep(200 * time.Millisecond) // Long enough for another launch to arrive.

			_, _ = io.WriteString(stderr, name)
			_, err := io.Copy(out, stdin)

			return "workload-" + name, 0, errors.Join(err)
		}}

		var harness activities.AgentHarness

		harness.Worker, harness.Run, harness.View = name, appRunner.Launch, absentWorkload
		pollAgent(t, conn, workflow.AgentLauncher, &harness, nil, t.Fail, noSlotWait)
	}

	// Submit to both queues in a mixed order before reading. The first launch came before polling.
	wants := []agent.Launch{early}    //nolint:prealloc // There are only seven.
	runs := []client.WorkflowRun{run} //nolint:prealloc // There are only seven.

	for _, name := range []string{agentBeta, agentBeta, agentAlpha, agentBeta, agentAlpha, agentAlpha} {
		wants = append(wants, launchFor(name))
		runs = append(runs,
			runAgent(ctx, conn, wants[len(runs)], workflow.AgentLauncher, 8*time.Minute))
	}

	for i, item := range runs {
		want, err := wants[i], item.Get(ctx, nil)
		// The use case gives a read two seconds, which a busy machine can exceed.
		got, readErr := temporalserver.AgentStarter{Client: conn}.Result(ctx, want.LaunchID)

		if err != nil || readErr != nil || got.LaunchID != want.LaunchID ||
			got.Worker != want.Worker || got.Stdout != want.Prompt ||
			got.Stderr != want.Worker ||
			got.WorkloadID != "workload-"+want.Worker ||
			got.Outcome != agent.Succeeded ||
			got.ExitCode == nil ||
			*got.ExitCode != 0 {
			t.Fatalf("agent result: %+v, workflow %v, read %v", got, err, readErr)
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
				activity.GetStartToCloseTimeout().AsDuration() != 31*time.Minute ||
				activity.GetScheduleToStartTimeout().AsDuration() > time.Hour ||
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

	var want agent.Result

	var log bytes.Buffer

	var harness activities.AgentHarness

	want.Outcome, want.Reason = agent.Failed, "workload-not-started"
	harness.Worker = agentAlpha
	harness.Log = slog.New(slog.NewTextHandler(&log, nil))
	harness.View = func(checkCtx context.Context, id string) (workload.LocalView, error) {
		check(t, checkCtx.Err())

		lookedUp = id

		return workload.LocalView{}, []error{os.ErrNotExist, nil, errAgentProbe}[presence]
	}

	harness.Run = func(work context.Context, _ agent.Launch) agent.Result {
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
		request.Prompt, want.Reason = "\x00bad", invalidLaunch
	case "wrong":
		request.Worker, want.Reason = agentBeta, "wrong-worker"
	case agentLost, cancelRun:
		want.Outcome, want.Reason = agent.Lost, exitUnknown
	case agentDeadline:
		want.Outcome, want.Reason = agent.TimedOut, timeLimit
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

// runAgentWithin returns the agent's workflow with short limits. Which limit ends an
// attempt must depend on what the harness does and not on a slow machine. The harness
// that beats has no heartbeat limit, so a beat that arrives late can't end it, and only
// StartToClose can. The silent one has no beat to be late, and its heartbeat limit is a
// second before StartToClose, as the server counts both from the same start.
func runAgentWithin(heartbeat time.Duration) func(
	sdkworkflow.Context, agent.Launch,
) (agent.Result, error) {
	var limits sdkworkflow.ActivityOptions

	limits.StartToCloseTimeout, limits.ScheduleToStartTimeout = 2*time.Second, 4*time.Second
	limits.HeartbeatTimeout = heartbeat

	return func(ctx sdkworkflow.Context, launch agent.Launch) (agent.Result, error) {
		return workflow.RunAgent(ctx, launch, limits)
	}
}

func TestAgentTimeouts(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	t.Cleanup(cancel)

	srv := startTemporal(t, "agent-boottest")

	conn := srv.Client

	short := runAgentWithin(time.Second)

	missing := runAgent(ctx, conn, launchFor("missing"), short, time.Second)
	err := missing.Get(ctx, nil)

	if !temporal.IsTimeoutError(err) {
		t.Fatalf("empty workflow queue: %v", err)
	}

	for _, scenario := range []struct {
		name      string
		beat      time.Duration
		heartbeat time.Duration
		want      enums.TimeoutType
	}{
		{"stalled", 100 * time.Millisecond, 0, enums.TIMEOUT_TYPE_START_TO_CLOSE},
		{"silent", 5 * time.Second, time.Second, enums.TIMEOUT_TYPE_HEARTBEAT},
	} {
		entry := runAgentWithin(scenario.heartbeat)

		var calls atomic.Int32

		var harness activities.AgentHarness

		release := make(chan struct{})
		harness.Worker, harness.Beat, harness.View = scenario.name, scenario.beat, absentWorkload
		harness.Run = func(context.Context, agent.Launch) agent.Result {
			calls.Add(1)
			<-release

			var late agent.Result // The attempt has already expired.

			return late
		}

		pollAgent(t, conn, entry, &harness, nil, t.Fail, noSlotWait)
		t.Cleanup(func() { close(release) })

		run := runAgent(ctx, conn, launchFor(scenario.name), entry, 10*time.Second)
		err := run.Get(ctx, nil)

		timeout, ok := errors.AsType[*temporal.TimeoutError](err)
		if !ok || timeout.TimeoutType() != scenario.want || calls.Load() != 1 {
			t.Fatalf("want %v, got %v with %d attempts", scenario.want, err, calls.Load())
		}

		expectEndings(ctx, t, conn, entry, scenario.name, scenario.want, run, missing)
	}
}

// expectEndings reads the attempt that timed out, launches that the worker's one slot
// then keeps from starting, and one that no worker polled for.
func expectEndings(
	ctx context.Context, t *testing.T, conn client.Client, short any, name string,
	by enums.TimeoutType, first, missing client.WorkflowRun,
) {
	t.Helper()

	want, reason := agent.TimedOut, "execution-timeout-workload-may-still-run"
	if by == enums.TIMEOUT_TYPE_HEARTBEAT {
		want, reason = agent.Lost, "heartbeat-timeout-workload-may-still-run"
	}

	expectResult(ctx, t, conn, first, want, reason)
	expectResult(ctx, t, conn, missing, agent.TimedOut, "activity-not-started")

	cut := runAgent(ctx, conn, launchFor(name), short, time.Second)
	expectResult(ctx, t, conn, cut, agent.TimedOut,
		"execution-timeout-workload-may-still-run")

	queued := runAgent(ctx, conn, launchFor(name), short, 10*time.Second)
	expectResult(ctx, t, conn, queued, agent.TimedOut, "activity-not-started")

	stopped := runAgent(ctx, conn, launchFor(name), short, 10*time.Second)
	check(t, conn.TerminateWorkflow(ctx, stopped.GetID(), "", "test"))
	expectResult(ctx, t, conn, stopped, agent.Lost, "execution-failed-workload-may-still-run")
}

// launches reads results as the server does.
func launches(conn client.Client) app.Service {
	starter := temporalserver.AgentStarter{Client: conn}

	return app.Service{ProjectID: "", Profiles: nil, Launches: starter, Repositories: nil}
}

// expectResult reads a workflow that ended without a result.
func expectResult(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
	outcome agent.Outcome, reason string,
) {
	t.Helper()

	_ = run.Get(ctx, nil) // It failed. Only the read matters.

	got, err := launches(conn).Result(ctx, strings.TrimPrefix(run.GetID(), "agent-launch/"))
	if err != nil || got.Outcome != outcome || got.Reason != reason || got.ExitCode != nil {
		t.Fatalf("want %s %s, got %+v, %v", outcome, reason, got, err)
	}
}

const slotTestLimit = 2 * time.Minute

func lockSlotFile(t *testing.T, path string) func() error {
	t.Helper()

	check(t, atomicfile.Create(path))

	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	unlock := sync.OnceValue(lock.Unlock)

	t.Cleanup(func() { _ = unlock() })

	return unlock
}

// waitForScheduledLaunch follows history until Temporal has enqueued the activity.
func waitForScheduledLaunch(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
) {
	t.Helper()

	events := conn.GetWorkflowHistory(
		ctx, run.GetID(), run.GetRunID(), true, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT,
	)
	for events.HasNext() {
		event, err := events.Next()
		check(t, err)

		if event.GetEventType() == enums.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED {
			return
		}
	}

	t.Fatal("workflow ended without scheduling the second launch")
}

func requireQueuedLaunch(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
) {
	t.Helper()

	// Temporal keeps the start of a retryable activity in mutable state until the attempt ends.
	info, err := conn.DescribeWorkflowExecution(ctx, run.GetID(), run.GetRunID())
	check(t, err)

	pending := info.GetPendingActivities()
	if len(pending) != 1 || pending[0].GetState() != enums.PENDING_ACTIVITY_STATE_SCHEDULED {
		t.Fatalf("second launch should still be scheduled: %v", pending)
	}
}

// V1 (#1906): launch 2 stays queued while launch 1's flock is held and runs after
// its release. go-testing-023: the test waits for real Temporal and OS lock
// events, with a separate watchdog for each case.
func TestAgentSlotWait(t *testing.T) {
	t.Parallel()

	srv := startTemporal(t, "agent-slot-wait")

	conn := srv.Client

	for _, scenario := range []struct {
		name    string
		outcome agent.Outcome
		reason  string
	}{
		{"slot-ok", agent.Succeeded, ""},
		{"slot-failed", agent.Failed, "harness-failed"},
		{"slot-timeout", agent.TimedOut, timeLimit},
		{"slot-lost", agent.Lost, exitUnknown},
		{slotCancel, agent.Lost, exitUnknown},
		{"slot-cleanup", agent.Failed, "workload-not-removed"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			checkSlotWaitCase(t, conn, scenario.name, scenario.outcome, scenario.reason)
		})
	}
}

func lockWaiter(
	lockPath string, waiting chan<- struct{}, expire <-chan struct{},
) func(context.Context) error {
	contended := sync.OnceFunc(func() { close(waiting) })

	return func(ctx context.Context) error {
		return files.Poll(ctx, func() error {
			lock, err := files.TryLock(lockPath, files.Exclusive)
			switch {
			case err == nil:
				return errors.Join(lock.Unlock())
			case !errors.Is(err, files.ErrLocked):
				return errors.Join(err)
			}

			contended()

			if expire == nil {
				return files.ErrLocked
			}

			// This test drives the timeout after it has observed the queued launch and the held lock.
			select {
			case <-expire:
				return fmt.Errorf("clear slot: %w", context.DeadlineExceeded)
			case <-ctx.Done():
				return errors.Join(ctx.Err())
			}
		})
	}
}

type slotHarnessProbe struct {
	firstStarted, secondStarted chan struct{}
	finishFirst                 func()
	calls                       atomic.Int32
}

func newSlotHarness(
	name string, outcome agent.Outcome, reason string,
) (*activities.AgentHarness, *slotHarnessProbe) {
	hold := make(chan struct{})

	var (
		harness activities.AgentHarness
		probe   slotHarnessProbe
	)

	probe.firstStarted, probe.secondStarted = make(chan struct{}), make(chan struct{})
	probe.finishFirst = sync.OnceFunc(func() { close(hold) })

	harness.Worker, harness.View = name, absentWorkload
	harness.Run = func(work context.Context, launch agent.Launch) agent.Result {
		var res agent.Result

		res.LaunchID, res.Worker, res.Outcome = launch.LaunchID, name, agent.Succeeded

		switch probe.calls.Add(1) {
		case 1:
			close(probe.firstStarted)

			select {
			case <-hold:
			case <-work.Done():
			}

			res.Outcome, res.Reason = outcome, reason
		case 2:
			close(probe.secondStarted)
		}

		return res
	}

	return &harness, &probe
}

type slotLaunchPair struct {
	first, second client.WorkflowRun
	unlock        func() error
}

func queueSlotLaunches(
	ctx context.Context, t *testing.T, conn client.Client,
	name, lockPath string, probe *slotHarnessProbe,
) slotLaunchPair {
	t.Helper()
	t.Cleanup(probe.finishFirst)

	first := runAgent(ctx, conn, launchFor(name), workflow.AgentLauncher, 8*time.Minute)

	select {
	case <-probe.firstStarted:
	case <-ctx.Done():
		t.Fatalf("first launch did not enter the harness: %v", ctx.Err())
	}

	unlock := lockSlotFile(t, lockPath)
	second := runAgent(ctx, conn, launchFor(name), workflow.AgentLauncher, 8*time.Minute)
	waitForScheduledLaunch(ctx, t, conn, second)

	return slotLaunchPair{first: first, second: second, unlock: unlock}
}

func requireSlotWait(ctx context.Context, t *testing.T, waiting, secondStarted <-chan struct{}) {
	t.Helper()

	select {
	case <-waiting:
	case <-secondStarted:
		t.Fatal("second launch entered the harness before the worker waited for the held slot")
	case <-ctx.Done():
		t.Fatalf("worker did not reach the held slot: %v", ctx.Err())
	}
}

func checkSlotWaitCase(
	t *testing.T, conn client.Client, name string, outcome agent.Outcome, reason string,
) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	defer cancel()

	lockPath := filepath.Join(t.TempDir(), ".worker-"+name)
	waiting := make(chan struct{})

	harness, probe := newSlotHarness(name, outcome, reason)
	wait := lockWaiter(lockPath, waiting, nil)
	pollAgent(t, conn, workflow.AgentLauncher, harness, nil, t.Fail, wait)

	runs := queueSlotLaunches(ctx, t, conn, name, lockPath, probe)
	if name == slotCancel {
		check(t, conn.CancelWorkflow(ctx, runs.first.GetID(), runs.first.GetRunID()))
	} else {
		probe.finishFirst()
	}

	var first agent.Result

	check(t, runs.first.Get(ctx, &first))

	if first.Outcome != outcome || first.Reason != reason {
		t.Fatalf("first=%+v, want %s %q", first, outcome, reason)
	}

	requireSlotWait(ctx, t, waiting, probe.secondStarted)
	requireQueuedLaunch(ctx, t, conn, runs.second)
	check(t, runs.unlock())

	var second agent.Result

	check(t, runs.second.Get(ctx, &second))

	if second.Outcome != agent.Succeeded || probe.calls.Load() != 2 {
		t.Fatalf("second=%+v calls=%d", second, probe.calls.Load())
	}
}

// V2 (#1906): expiry while a flock is held stops the worker and leaves the
// second launch queued. go-testing-023: this uses real Temporal and OS lock
// events, with a watchdog for the fixture and explicit control of expiry.
func TestAgentSlotTimeout(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	defer cancel()

	srv := startTemporal(t, "agent-slot-timeout")

	conn, name := srv.Client, "slot-stuck"
	lockPath := filepath.Join(t.TempDir(), ".worker-"+name)
	waiting, expire := make(chan struct{}), make(chan struct{})
	fatal := make(chan error, 1)

	stopped, stopWorker := context.WithCancel(t.Context())
	defer stopWorker()

	harness, probe := newSlotHarness(name, agent.Succeeded, "")
	stop := pollAgent(t, conn, workflow.AgentLauncher, harness, fatal, stopWorker,
		lockWaiter(lockPath, waiting, expire))

	runs := queueSlotLaunches(ctx, t, conn, name, lockPath, probe)
	probe.finishFirst()

	var first agent.Result

	check(t, runs.first.Get(ctx, &first))

	if first.Outcome != agent.Succeeded {
		t.Fatalf("first=%+v, want succeeded", first)
	}

	requireSlotWait(ctx, t, waiting, probe.secondStarted)
	requireQueuedLaunch(ctx, t, conn, runs.second)
	close(expire)

	select {
	case <-stopped.Done():
	case <-probe.secondStarted:
		t.Fatal("second launch started after expiry while the slot lock was held")
	case <-ctx.Done():
		t.Fatalf("worker did not stop after slot expiry: %v", ctx.Err())
	}

	// AgentWorkerOptions sends the fatal error before it cancels the worker.
	select {
	case err := <-fatal:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("fatal=%v, want DeadlineExceeded", err)
		}
	default:
		t.Fatal("worker stopped without reporting the slot deadline")
	}

	stop()
	requireQueuedLaunch(ctx, t, conn, runs.second)
}
