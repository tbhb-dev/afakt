// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package servertest_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"

	sdkworkflow "go.temporal.io/sdk/workflow"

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

	return result, errors.Join(err)
}

// Safety: a launch with a field that the worker doesn't know starts no workload, from the
// workflow or from the activity, and its result names the first such field.
func TestAgentUnknownField(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), slotTestLimit)
	t.Cleanup(cancel)

	conn := startTemporal(t, "agent-unknown").Client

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

		harness.Worker = path.worker
		harness.Run = func(context.Context, agent.Launch) agent.Result {
			workloads.Add(1)

			var result agent.Result

			return result
		}

		pollAgent(t, conn, path.entry, &harness, freeGate())

		for _, test := range invalidSettings() {
			launch := launchFor(path.worker)
			data, err := json.Marshal(launch)
			check(t, err)

			var opts client.StartWorkflowOptions

			opts.ID = "agent-launch/" + launch.LaunchID
			opts.TaskQueue = workflow.WorkerQueue(path.worker)
			stored := strings.Replace(string(data), "{", "{"+test.fields+",", 1)

			run, err := conn.ExecuteWorkflow(ctx, opts, path.workflow, json.RawMessage(stored))
			if err != nil || run == nil {
				panic(err) // The analyzer needs a terminating path.
			}

			check(t, run.Get(ctx, nil))

			got, err := launches(conn).Result(ctx, launch.LaunchID)
			check(t, err)

			if !refusedBeforeStart(got, test.want) || workloads.Load() != 0 {
				t.Errorf("%s: %+v after %d workloads", path.workflow, got, workloads.Load())
			}

			assertActivities(ctx, t, conn, run, path.activities)
		}
	}
}

type invalidSetting struct{ fields, want string }

func invalidSettings() []invalidSetting {
	return []invalidSetting{
		{`"zeta\n":[],"allowedCommands":[]`, `unknown field "zeta\n"`},
		{`"llm_profile":"claude-code:primary"`, `unknown field "llm_profile"`},
		{`"harnessSettings":{"AllowedCommands":[]}`, `unknown field "AllowedCommands"`},
		{
			`"harnessSettings":{"allowedCommands":[{"command":"cat","X":0,"A":0}]}`,
			`unknown field "X"`,
		},
		{`"harnessSettings":null`, agent.AllowedCommandsField},
		{`"harnessSettings":{"allowedCommands":null}`, agent.AllowedCommandsField},
	}
}

func refusedBeforeStart(got agent.Result, reason string) bool {
	return got.Outcome == agent.Failed && got.Reason == invalidLaunch && got.ExitCode == nil &&
		got.Stderr == "invalid agent launch: "+reason && got.WorkloadID == ""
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
