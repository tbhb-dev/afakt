// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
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

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	app "go.tbhb.dev/afakt/internal/app/workload"
	bootworker "go.tbhb.dev/afakt/internal/bootstrap/worker"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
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
	slotCancel    = "slot-cancel"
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

func pollAgent(
	t *testing.T, conn client.Client, entry any, harness *activities.AgentHarness,
	fatal chan<- error, cancel context.CancelFunc, wait func(context.Context) error,
) func() {
	t.Helper()

	opts, err := bootworker.AgentWorkerOptions(fatal, cancel, wait)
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

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	srv := temporalserver.Start("agent-boottest")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()
	early := launchFor(agentAlpha)
	// The server's execution timeout cuts no activity timeout.
	check(t, (temporalserver.AgentStarter{Client: conn}).Start(ctx, early))
	run := conn.GetWorkflow(ctx, "agent-launch/"+early.LaunchID, "")

	for _, name := range []string{agentAlpha, agentBeta} {
		var busy atomic.Int32

		appRunner := app.Agent{Run: func(
			_ context.Context, opts workload.LocalOptions, argv []string, out, stderr io.Writer,
		) (string, int, error) {
			if busy.Add(1) > 1 || opts.Worker != name {
				t.Errorf("concurrent launch or unexpected worker %q (want %q)", opts.Worker, name)
			}
			defer busy.Add(-1)

			time.Sleep(200 * time.Millisecond) // Long enough for another launch to arrive.

			_, outErr := io.WriteString(out, name)
			_, err := io.WriteString(stderr, argv[len(argv)-1])

			return "workload-" + name, 0, errors.Join(outErr, err)
		}}

		var harness activities.AgentHarness

		harness.Worker, harness.Run, harness.View = name, appRunner.Launch, absentWorkload
		pollAgent(t, conn, workflow.AgentLauncher, &harness, nil, t.Fail, noSlotWait)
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
		read, readErr := temporalserver.AgentStarter{Client: conn}.Result(ctx, want.LaunchID)

		if err != nil || readErr != nil || !reflect.DeepEqual(read, got) ||
			got.LaunchID != want.LaunchID || got.Worker != want.Worker ||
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
				activity.GetScheduleToCloseTimeout().AsDuration() != time.Hour ||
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
		want.Outcome, want.Reason = agentrun.Lost, exitUnknown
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

			var late workload.AgentResult // The attempt has already expired.

			return late
		}

		pollAgent(t, conn, short, &harness, nil, t.Fail, noSlotWait)
		t.Cleanup(func() { close(release) })

		run := runAgent(ctx, conn, launchFor(scenario.name), short, 10*time.Second)
		err := run.Get(ctx, nil)

		timeout, ok := errors.AsType[*temporal.TimeoutError](err)
		if !ok || timeout.TimeoutType() != scenario.want || calls.Load() != 1 {
			t.Fatalf("want %v, got %v with %d attempts", scenario.want, err, calls.Load())
		}

		expectEndings(ctx, t, conn, short, scenario.name, scenario.want, run, missing)
	}
}

// expectEndings reads the attempt that timed out, launches that the worker's one slot
// then keeps from starting, and one that no worker polled for.
func expectEndings(
	ctx context.Context, t *testing.T, conn client.Client, short any, name string,
	by enums.TimeoutType, first, missing client.WorkflowRun,
) {
	t.Helper()

	want, reason := agentrun.TimedOut, "execution-timeout-workload-may-still-run"
	if by == enums.TIMEOUT_TYPE_HEARTBEAT {
		want, reason = agentrun.Lost, "heartbeat-timeout-workload-may-still-run"
	}

	expectResult(ctx, t, conn, first, want, reason)
	expectResult(ctx, t, conn, missing, agentrun.TimedOut, "activity-not-started")

	cut := runAgent(ctx, conn, launchFor(name), short, time.Second)
	expectResult(ctx, t, conn, cut, agentrun.TimedOut,
		"execution-timeout-workload-may-still-run")

	queued := runAgent(ctx, conn, launchFor(name), short, 10*time.Second)
	expectResult(ctx, t, conn, queued, agentrun.TimedOut, "activity-not-started")

	stopped := runAgent(ctx, conn, launchFor(name), short, 10*time.Second)
	check(t, conn.TerminateWorkflow(ctx, stopped.GetID(), "", "test"))
	expectResult(ctx, t, conn, stopped, agentrun.Lost, "execution-failed-workload-may-still-run")
}

// expectResult reads a workflow that ended without a result.
func expectResult(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
	outcome agentrun.Outcome, reason string,
) {
	t.Helper()

	_ = run.Get(ctx, nil) // It failed. Only the read matters.

	results := temporalserver.AgentStarter{Client: conn}

	got, err := results.Result(ctx, strings.TrimPrefix(run.GetID(), "agent-launch/"))
	if err != nil || got.Outcome != outcome || got.Reason != reason || got.ExitCode != nil {
		t.Fatalf("want %s %s, got %+v, %v", outcome, reason, got, err)
	}
}

func lockSlotFile(t *testing.T, path string) func() error {
	t.Helper()

	check(t, files.Create(path))

	lock, err := host.New().TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	return lock.Unlock
}

func activityStarted(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
) bool {
	t.Helper()

	events := conn.GetWorkflowHistory(
		ctx, run.GetID(), run.GetRunID(), false, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT,
	)
	for events.HasNext() {
		event, err := events.Next()
		check(t, err)

		if event.GetEventType() == enums.EVENT_TYPE_ACTIVITY_TASK_STARTED {
			return true
		}
	}

	return false
}

// V1 (#1906): with a real flock held after launch 1 finishes (across every end
// outcome), launch 1's result is already recorded in Temporal and launch 2 starts
// only after the lock is released. go-testing-023: real Temporal and OS flock
// require real time outside synctest; ctx bounds the test.
func TestAgentSlotWait(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	srv := temporalserver.Start("agent-slot-wait")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()

	for _, scenario := range []struct {
		name    string
		outcome agentrun.Outcome
		reason  string
	}{
		{"slot-ok", agentrun.Succeeded, ""},
		{"slot-failed", agentrun.Failed, "harness-failed"},
		{"slot-timeout", agentrun.TimedOut, "time-limit"},
		{"slot-lost", agentrun.Lost, exitUnknown},
		{slotCancel, agentrun.Lost, exitUnknown},
		{"slot-cleanup", agentrun.Failed, "workload-not-removed"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			checkSlotWaitCase(ctx, t, conn, scenario.name, scenario.outcome, scenario.reason)
		})
	}
}

func lockWaiter(
	lockPath string, limit time.Duration, entered chan<- struct{},
) func(context.Context) error {
	var once sync.Once

	return func(wctx context.Context) error {
		if entered != nil {
			once.Do(func() { close(entered) })
		}

		waitCtx := wctx

		if limit > 0 {
			var done context.CancelFunc

			waitCtx, done = context.WithTimeout(wctx, limit)
			defer done()
		}

		lock, err := host.New().WaitLock(waitCtx, lockPath, files.Exclusive)
		if err != nil {
			return fmt.Errorf("clear slot: %w", err)
		}

		return errors.Join(lock.Unlock())
	}
}

func newSlotHarness(
	t *testing.T, name, lockPath string, outcome agentrun.Outcome, reason string,
	locked chan<- func() error, inFirst chan<- struct{}, hold <-chan struct{},
) (*activities.AgentHarness, *atomic.Int32) {
	t.Helper()

	var (
		calls   atomic.Int32
		harness activities.AgentHarness
	)

	harness.Worker, harness.View = name, absentWorkload
	harness.Run = func(work context.Context, launch workload.AgentLaunch) workload.AgentResult {
		var res workload.AgentResult

		res.LaunchID, res.Worker, res.Outcome = launch.LaunchID, name, agentrun.Succeeded
		if calls.Add(1) != 1 {
			return res
		}

		locked <- lockSlotFile(t, lockPath)

		res.Outcome, res.Reason = outcome, reason

		if inFirst != nil {
			close(inFirst)
			waitForHold(work, hold)
		}

		return res
	}

	return &harness, &calls
}

func waitForHold(work context.Context, hold <-chan struct{}) {
	if hold != nil {
		<-hold

		return
	}

	<-work.Done()
}

func checkSlotWaitCase(
	ctx context.Context, t *testing.T, conn client.Client,
	name string, outcome agentrun.Outcome, reason string,
) {
	t.Helper()

	lockPath := filepath.Join(t.TempDir(), ".worker-"+name)
	waiting, inFirst := make(chan struct{}), make(chan struct{})
	locked := make(chan func() error, 1)

	var entered chan<- struct{}
	if name == slotCancel {
		entered = inFirst
	}

	harness, calls := newSlotHarness(t, name, lockPath, outcome, reason, locked, entered, nil)
	pollAgent(t, conn, workflow.AgentLauncher, harness, nil, t.Fail,
		lockWaiter(lockPath, 0, waiting))

	run1 := runAgent(ctx, conn, launchFor(name), workflow.AgentLauncher, 8*time.Minute)
	if name == slotCancel {
		<-inFirst
		check(t, conn.CancelWorkflow(ctx, run1.GetID(), run1.GetRunID()))
	}

	var first workload.AgentResult

	check(t, run1.Get(ctx, &first))

	unlock := <-locked

	t.Cleanup(func() { _ = unlock() })

	run2 := runAgent(ctx, conn, launchFor(name), workflow.AgentLauncher, 8*time.Minute)

	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal("worker did not wait for slot lock")
	}

	assertSecondWaits(ctx, t, conn, run2, calls, first, outcome, reason)
	check(t, unlock())

	var second workload.AgentResult

	check(t, run2.Get(ctx, &second))

	if second.Outcome != agentrun.Succeeded || calls.Load() != 2 {
		t.Fatalf("second=%+v calls=%d", second, calls.Load())
	}
}

func assertSecondWaits(
	ctx context.Context, t *testing.T, conn client.Client, run2 client.WorkflowRun,
	calls *atomic.Int32, first workload.AgentResult, outcome agentrun.Outcome, reason string,
) {
	t.Helper()

	if calls.Load() != 1 || activityStarted(ctx, t, conn, run2) ||
		first.Outcome != outcome || first.Reason != reason {
		t.Fatalf("first=%+v calls=%d", first, calls.Load())
	}
}

// V2 (#1906): with a real flock that nobody releases, the worker ends with a slot
// error and the queued second launch stays unstarted. go-testing-023: real
// Temporal and OS flock require real time outside synctest; ctx bounds the test.
func TestAgentSlotTimeout(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	srv := temporalserver.Start("agent-slot-timeout")
	t.Cleanup(srv.Stop)

	conn, name := srv.GetDefaultClient(), "slot-stuck"
	lockPath := filepath.Join(t.TempDir(), ".worker-"+name)
	fatal := make(chan error, 1)

	stopCtx, stopWorker := context.WithCancel(ctx)
	defer stopWorker()

	inFirst, hold := make(chan struct{}), make(chan struct{})
	locked := make(chan func() error, 1)
	harness, _ := newSlotHarness(t, name, lockPath, agentrun.Succeeded, "", locked, inFirst, hold)
	stop := pollAgent(t, conn, workflow.AgentLauncher, harness, fatal, stopWorker,
		lockWaiter(lockPath, 200*time.Millisecond, nil))

	run1 := runAgent(ctx, conn, launchFor(name), workflow.AgentLauncher, 8*time.Minute)

	<-inFirst

	unlock := <-locked

	t.Cleanup(func() { _ = unlock() })

	run2 := runAgent(ctx, conn, launchFor(name), workflow.AgentLauncher, 8*time.Minute)

	close(hold)

	var first workload.AgentResult

	check(t, run1.Get(ctx, &first))

	select {
	case err := <-fatal:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("fatal=%v, want DeadlineExceeded", err)
		}
	case <-stopCtx.Done():
		t.Fatal("worker stopped without fatal error")
	}

	stop()

	if activityStarted(ctx, t, conn, run2) {
		t.Fatal("queued launch was started despite stuck slot")
	}
}
