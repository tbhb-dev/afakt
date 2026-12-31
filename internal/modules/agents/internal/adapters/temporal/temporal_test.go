// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporal_test

import (
	"context"
	"log/slog"
	"testing"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/temporal"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

const (
	queue    = "agents-test"
	launchID = "agent_launch_01kc000000e008000000000001"
)

// run returns the ID of the latest run of the launch's workflow, which has to be one of
// the launch's workflow on the queue.
func run(t *testing.T, connected client.Client) string {
	t.Helper()

	described, err := connected.DescribeWorkflowExecution(
		t.Context(), "agent-launch/"+launchID, "",
	)
	if err != nil {
		t.Fatal(err)
	}

	info := described.GetWorkflowExecutionInfo()
	if info.GetType().GetName() != "AgentLaunch" || info.GetTaskQueue() != queue {
		t.Errorf("a workflow %s on %s", info.GetType().GetName(), info.GetTaskQueue())
	}

	return info.GetExecution().GetRunId()
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// A new launch gets one workflow. After one that ended without the launch's result, only
// Ensure starts another.
func TestLaunches(t *testing.T) {
	t.Parallel()

	running, err := temporalserver.Open(
		t.Context(), "", "", "test", t.TempDir(), slog.New(slog.DiscardHandler),
	)
	must(t, err)
	t.Cleanup(func() {
		err := running.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	launches := temporal.Launches{Client: running.Client, Queue: queue}

	// Without an answer from Temporal, nothing says that the launch started.
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	if launches.Start(canceled, launchID) == nil {
		t.Error("a start without an answer is no error")
	}

	must(t, launches.Start(t.Context(), launchID))
	first := run(t, running.Client)

	// A second start, as after a sweep, is no error and no second run.
	must(t, launches.Start(t.Context(), launchID))
	must(t, launches.Ensure(t.Context(), launchID))

	if got := run(t, running.Client); got != first {
		t.Errorf("a second run %s beside %s", got, first)
	}

	must(t, running.Client.TerminateWorkflow(t.Context(), "agent-launch/"+launchID, "", "test"))
	must(t, launches.Start(t.Context(), launchID))

	if got := run(t, running.Client); got != first {
		t.Errorf("Start made the run %s after %s had ended", got, first)
	}

	must(t, launches.Ensure(t.Context(), launchID))

	if got := run(t, running.Client); got == first {
		t.Error("Ensure made no run after the first had ended")
	}
}
