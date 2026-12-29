// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package servertest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"

	sdkworkflow "go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	app "go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Safety: the run ends at the launch's limit. A removal that then needs all of its 30
// seconds ends before the activity does, and no workload counts as left behind.
func TestAgentTimeLimit(t *testing.T) {
	t.Parallel()

	for _, seconds := range []int{agent.MinTimeLimit, agent.MaxTimeLimit} {
		synctest.Test(t, func(t *testing.T) {
			launch := launchFor(agentAlpha)
			launch.TimeLimitSeconds = seconds

			// Temporal ends the activity's context at its StartToClose timeout.
			ctx, cancel := context.WithTimeout(t.Context(), launch.Limits(0).Activity)
			defer cancel()

			runner := app.Runner{Run: func(
				work context.Context, _ workload.LocalOptions, _ *workload.BundleInfo,
				_ io.ReadSeeker, _ []string, _ io.Reader, _, _ io.Writer,
			) (string, int, error) {
				<-work.Done()
				time.Sleep(30 * time.Second) // The removal.

				return "workload-test", -1, context.Cause(work)
			}}

			var harness activities.AgentHarness

			harness.Worker, harness.Run, harness.View = agentAlpha, runner.Launch, absentWorkload
			began := time.Now()
			got, err := harness.RunHarness(ctx, launch)
			check(t, err)

			took, want := time.Since(began), time.Duration(seconds+30)*time.Second
			if got.Outcome != agent.TimedOut || got.Reason != timeLimit || took != want ||
				ctx.Err() != nil {
				t.Errorf("limit %d: %+v after %v, %v", seconds, got, took, ctx.Err())
			}
		})
	}
}

// launchTimes are what a history says about the times of one launch.
type launchTimes struct {
	activity *history.ActivityTaskScheduledEventAttributes // Nil if none was scheduled.
	workflow time.Duration                                 // Its execution timeout.
	passed   time.Duration                                 // From the submission to the task that scheduled the activity.
}

func timesOf(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun,
) launchTimes {
	t.Helper()

	var (
		times     launchTimes
		submitted time.Time
	)

	events := conn.GetWorkflowHistory(ctx, run.GetID(), run.GetRunID(), false, 0)
	for events.HasNext() {
		event, err := events.Next()
		if err != nil || event == nil {
			panic(err) // The analyzer needs a terminating path.
		}

		if started := event.GetWorkflowExecutionStartedEventAttributes(); started != nil {
			submitted = event.GetEventTime().AsTime()
			times.workflow = started.GetWorkflowExecutionTimeout().AsDuration()
		}

		if event.GetWorkflowTaskStartedEventAttributes() != nil {
			times.passed = event.GetEventTime().AsTime().Sub(submitted)
		}

		if times.activity = event.GetActivityTaskScheduledEventAttributes(); times.activity != nil {
			break
		}
	}

	return times
}

// Safety: Temporal gets the numbers of the launch, and the wait for its worker counts
// from the submission and not from the moment when a worker takes the workflow.
func TestAgentLaunchNumbers(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	t.Cleanup(cancel)

	srv := temporalserver.Start("agent-boottest")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()
	limits := []int{agent.MinTimeLimit, agent.DefaultTimeLimit, agent.MaxTimeLimit}
	launched := make([]agent.Launch, len(limits))

	for i, seconds := range limits {
		launched[i] = launchFor(fmt.Sprint("limit-", seconds))
		launched[i].TimeLimitSeconds = seconds
		check(t, (temporalserver.AgentStarter{Client: conn}).Start(ctx, launched[i]))
	}

	time.Sleep(time.Second) // No worker polls yet, so some of the hour passes.

	for _, launch := range launched {
		var harness activities.AgentHarness

		harness.Worker, harness.View = launch.Worker, absentWorkload
		harness.Run = func(context.Context, agent.Launch) agent.Result {
			var done agent.Result

			done.Outcome = agent.Succeeded

			return done
		}

		pollAgent(t, conn, workflow.AgentLauncher, &harness, nil, t.Fail, noSlotWait)

		run := conn.GetWorkflow(ctx, "agent-launch/"+launch.LaunchID, "")
		check(t, run.Get(ctx, nil))

		times := timesOf(ctx, t, conn, run)
		got, whole := times.activity, times.workflow
		limit := time.Duration(launch.TimeLimitSeconds) * time.Second
		wait := got.GetScheduleToStartTimeout().AsDuration()

		// Temporal puts the workflow's limit where the activity has no ScheduleToClose.
		if whole != time.Hour+limit+2*time.Minute ||
			got.GetScheduleToCloseTimeout().AsDuration() != whole ||
			got.GetStartToCloseTimeout().AsDuration() != limit+time.Minute ||
			got.GetHeartbeatTimeout().AsDuration() != time.Minute ||
			wait != time.Hour-times.passed || wait > time.Hour-time.Second {
			t.Fatalf("limit %v, taken after %v, workflow %v: %v", limit, times.passed, whole, got)
		}
	}
}

// Safety: no limit outside its bounds becomes a timeout, also in a workflow that
// somebody started without the server's check.
func TestAgentUncheckedLimit(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	t.Cleanup(cancel)

	srv := temporalserver.Start("agent-boottest")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()

	var harness activities.AgentHarness

	harness.Worker, harness.View = agentAlpha, absentWorkload
	pollAgent(t, conn, workflow.AgentLauncher, &harness, nil, t.Fail, noSlotWait)

	for _, seconds := range []int{math.MinInt, -1, 0, 59, 7201, math.MaxInt} {
		launch := launchFor(agentAlpha)
		launch.TimeLimitSeconds = seconds
		run := runAgent(ctx, conn, launch, workflow.AgentLauncher, time.Minute)
		check(t, run.Get(ctx, nil))

		scheduled := timesOf(ctx, t, conn, run).activity
		got, err := launches(conn).Result(ctx, launch.LaunchID)

		if scheduled != nil || err != nil || got.Outcome != agent.Failed ||
			got.Reason != "invalid-launch" {
			t.Errorf("limit %d: %v, %+v, %v", seconds, scheduled, got, err)
		}
	}

	// These don't fit the launch's number, so the workflow can't even read its input.
	checkUnreadableLimits(ctx, t, conn, "1800.5", "99999999999999999999")
}

func checkUnreadableLimits(
	ctx context.Context, t *testing.T, conn client.Client, limits ...string,
) {
	t.Helper()

	for _, seconds := range limits {
		launch := launchFor(agentAlpha)
		data, err := json.Marshal(launch)
		check(t, err)

		raw := strings.Replace(string(data), `seconds":1800`, `seconds":`+seconds, 1)

		var opts client.StartWorkflowOptions

		opts.TaskQueue = workflow.WorkerQueue(agentAlpha)
		opts.WorkflowExecutionTimeout = 5 * time.Second

		run, err := conn.ExecuteWorkflow(ctx, opts, "AgentLauncher", json.RawMessage(raw))
		if err != nil || run == nil {
			panic(err) // The analyzer needs a terminating path.
		}

		failed := run.Get(ctx, nil)

		if scheduled := timesOf(ctx, t, conn, run).activity; scheduled != nil || failed == nil {
			t.Errorf("limit %s: %v, %v", seconds, scheduled, failed)
		}
	}
}

// Safety and liveness: a launch that waited for the busy worker still has its whole
// limit, and one without time left to be taken is never scheduled.
func TestAgentWait(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	t.Cleanup(cancel)

	srv := temporalserver.Start("agent-boottest")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()

	var limits sdkworkflow.ActivityOptions

	limits.StartToCloseTimeout, limits.ScheduleToStartTimeout = 30*time.Second, 30*time.Second
	entry := func(ctx sdkworkflow.Context, launch agent.Launch) (agent.Result, error) {
		return workflow.RunAgent(ctx, launch, limits)
	}

	taken, finish := make(chan activity.Info, 2), make(chan struct{})

	var harness activities.AgentHarness

	harness.Worker, harness.View = agentAlpha, absentWorkload
	harness.Run = func(work context.Context, _ agent.Launch) agent.Result {
		return hold(work, taken, finish)
	}

	pollAgent(t, conn, entry, &harness, nil, t.Fail, noSlotWait)

	first := runAgent(ctx, conn, launchFor(agentAlpha), entry, time.Minute)

	select {
	case <-taken:
	case <-ctx.Done():
		t.Fatalf("the first launch did not start: %v", ctx.Err())
	}

	second := runAgent(ctx, conn, launchFor(agentAlpha), entry, time.Minute)
	waitForScheduledLaunch(ctx, t, conn, second)
	time.Sleep(2 * time.Second) // The second launch waits at least this long.
	close(finish)
	check(t, first.Get(ctx, nil))
	check(t, second.Get(ctx, nil))

	// The SDK counts the deadline from the worker's receipt, so it's never earlier.
	info := <-taken
	if info.StartedTime.Sub(info.ScheduledTime) < 2*time.Second ||
		info.Deadline.Sub(info.StartedTime) < limits.StartToCloseTimeout {
		t.Errorf("waited %v, then had %v", info.StartedTime.Sub(info.ScheduledTime),
			info.Deadline.Sub(info.StartedTime))
	}

	limits.ScheduleToStartTimeout = 0
	late := runAgent(ctx, conn, launchFor(agentAlpha), entry, time.Minute)
	expectResult(ctx, t, conn, late, agent.TimedOut, agent.NotTaken)

	if scheduled := timesOf(ctx, t, conn, late).activity; scheduled != nil {
		t.Errorf("scheduled without time to be taken: %v", scheduled)
	}
}

// hold is an agent that says when it starts, and succeeds once finish closes.
func hold(work context.Context, taken chan<- activity.Info, finish <-chan struct{}) agent.Result {
	taken <- activity.GetInfo(work)

	<-finish

	var done agent.Result

	done.Outcome = agent.Succeeded

	return done
}
