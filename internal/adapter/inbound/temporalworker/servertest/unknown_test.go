// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package servertest_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"

	sdkworkflow "go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// runStored gives RunHarness a launch as it's stored, without AgentLauncher's check.
func runStored(ctx sdkworkflow.Context, stored json.RawMessage) (agent.Result, error) {
	var limits sdkworkflow.ActivityOptions

	limits.StartToCloseTimeout = time.Minute

	var result agent.Result

	err := sdkworkflow.ExecuteActivity(
		sdkworkflow.WithActivityOptions(ctx, limits), "RunHarness", stored,
	).Get(ctx, &result)

	return result, err //nolint:wrapcheck // The test reads Temporal's own failure.
}

// Safety: a launch with a field that the worker doesn't know starts no workload, from the
// workflow or from the activity, and its result names the first such field.
func TestAgentUnknownField(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	t.Cleanup(cancel)

	srv := temporalserver.Start("agent-unknown")
	t.Cleanup(srv.Stop)

	conn := srv.GetDefaultClient()

	for _, path := range []struct {
		worker, workflow string
		entry            any
		activities       int
	}{
		{agentAlpha, "AgentLauncher", workflow.AgentLauncher, 0},
		{agentBeta, "runStored", runStored, 1},
	} {
		var workloads atomic.Int32

		var harness activities.AgentHarness

		harness.Worker, harness.View = path.worker, absentWorkload
		harness.Run = func(context.Context, agent.Launch) agent.Result {
			workloads.Add(1)

			var result agent.Result

			return result
		}

		pollAgent(t, conn, path.entry, &harness, nil, t.Fail, noSlotWait)

		launch := launchFor(path.worker)
		data, err := json.Marshal(launch)
		check(t, err)

		var opts client.StartWorkflowOptions

		opts.ID, opts.TaskQueue = "agent-launch/"+launch.LaunchID, workflow.WorkerQueue(path.worker)
		// The names aren't in the order of the alphabet, and one tries to add a line.
		stored := strings.Replace(string(data), "{", `{"zeta\n":[],"allowed_commands":[],`, 1)

		run, err := conn.ExecuteWorkflow(ctx, opts, path.workflow, json.RawMessage(stored))
		if err != nil || run == nil {
			panic(err) // The analyzer needs a terminating path.
		}

		check(t, run.Get(ctx, nil))

		got, err := launches(conn).Result(ctx, launch.LaunchID)
		check(t, err)

		if got.Outcome != agent.Failed || got.Reason != "invalid-launch" || got.ExitCode != nil ||
			got.Stderr != `invalid agent launch: unknown field "zeta\n"` || got.WorkloadID != "" ||
			workloads.Load() != 0 {
			t.Errorf("%s: %+v after %d workloads", path.workflow, got, workloads.Load())
		}

		assertActivities(ctx, t, conn, run, path.activities)
	}
}

// assertActivities counts the attempts that a workflow scheduled.
func assertActivities(
	ctx context.Context, t *testing.T, conn client.Client, run client.WorkflowRun, want int,
) {
	t.Helper()

	events := conn.GetWorkflowHistory(
		ctx, run.GetID(), run.GetRunID(), false, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT,
	)

	var history []string

	for events.HasNext() {
		event, err := events.Next()
		check(t, err)

		history = append(history, event.GetEventType().String())
	}

	scheduled := strings.Count(strings.Join(history, " "), "ActivityTaskScheduled")
	if scheduled != want {
		t.Errorf("scheduled %d activities, want %d: %v", scheduled, want, history)
	}
}
