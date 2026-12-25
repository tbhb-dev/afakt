// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	sdkworkflow "go.temporal.io/sdk/workflow"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	bootworker "go.tbhb.dev/afakt/internal/bootstrap/worker"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func agentLaunch(name, prompt string) workload.AgentLaunch {
	return workload.AgentLaunch{LaunchID: typeid.New("agent_launch", time.Now()), Worker: name, Harness: "claude", LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: prompt}
}

func startAgent(t *testing.T, ctx context.Context, conn client.Client, queue, id string, wf any, l workload.AgentLaunch, limit time.Duration) string {
	t.Helper()
	var o client.StartWorkflowOptions
	o.ID, o.TaskQueue, o.WorkflowExecutionTimeout = id, queue, limit
	if _, err := conn.ExecuteWorkflow(ctx, o, wf, l); err != nil {
		t.Fatalf("ExecuteWorkflow(%s): %v", id, err)
	}
	return id
}

func serveAgent(conn client.Client, name string, r activities.AgentRunner) worker.Worker {
	w := worker.New(conn, workflow.WorkerQueue(name), worker.Options{MaxHeartbeatThrottleInterval: 50 * time.Millisecond}) //nolint:exhaustruct_v5 // Defaults.
	w.RegisterWorkflow(workflow.AgentLauncher)
	w.RegisterActivity(&activities.AgentHarness{Worker: name, Run: r}) //nolint:exhaustruct_v5 // Defaults.
	return w
}

func okRunner(name string, rec func(workload.AgentLaunch)) activities.AgentRunner {
	return func(_ context.Context, l workload.AgentLaunch) (workload.AgentResult, error) {
		if rec != nil {
			rec(l)
		}
		code := 0
		return workload.AgentResult{LaunchID: l.LaunchID, Worker: name, WorkloadID: "workload_ok", Outcome: agentrun.Succeeded, ExitCode: &code, Stdout: "READY"}, nil //nolint:exhaustruct_v5 // Success.
	}
}

func TestAgentWorkflowAndPlacement(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	srv := temporalserver.Start("test")
	defer srv.Stop()

	conn, qA := srv.GetDefaultClient(), workflow.WorkerQueue("alpha")

	var cfg config.Config

	cfg.WorkerName = "alpha"
	if bootworker.Run(ctx, slog.New(slog.NewJSONHandler(io.Discard, nil)), cfg) == nil {
		t.Fatal("Run accepted named worker without runner")
	}

	// Start one launch before polling begins.
	early := agentLaunch("alpha", "before")
	earlyID := startAgent(t, ctx, conn, qA, "agent-launch/"+early.LaunchID, workflow.AgentLauncher, early, 8*time.Minute)

	var mu sync.Mutex

	seen := map[string]string{}
	rec := func(n string) activities.AgentRunner {
		return okRunner(n, func(l workload.AgentLaunch) { mu.Lock(); seen[l.LaunchID] = n; mu.Unlock() })
	}

	wA, wB := serveAgent(conn, "alpha", rec("alpha")), serveAgent(conn, "beta", rec("beta"))
	check(t, wA.Start())
	defer wA.Stop()
	check(t, wB.Start())
	defer wB.Stop()

	// Check early launch and shuffled launches across both queues.
	type checkCase struct{ target, id string; launch workload.AgentLaunch }
	cases := []checkCase{{"alpha", earlyID, early}}
	for _, target := range []string{"alpha", "beta", "beta", "alpha"} {
		l := agentLaunch(target, "ping")
		cases = append(cases, checkCase{target, startAgent(t, ctx, conn, workflow.WorkerQueue(target), "agent-launch/"+l.LaunchID, workflow.AgentLauncher, l, 8*time.Minute), l})
	}
	for _, tc := range cases {
		var got workload.AgentResult
		check(t, conn.GetWorkflow(ctx, tc.id, "").Get(ctx, &got))
		if got.LaunchID != tc.launch.LaunchID || got.Worker != tc.target || got.Outcome != agentrun.Succeeded || got.ExitCode == nil || *got.ExitCode != 0 || (tc.id != earlyID && seen[tc.launch.LaunchID] != tc.target) {
			t.Fatalf("%s: %+v", tc.target, got)
		}
	}

	wrong := agentLaunch("beta", "wrong")
	var got workload.AgentResult
	check(t, conn.GetWorkflow(ctx, startAgent(t, ctx, conn, qA, "agent-launch/"+wrong.LaunchID, workflow.AgentLauncher, wrong, 8*time.Minute), "").Get(ctx, &got))
	if got.Outcome != agentrun.Failed || got.Reason != "wrong-worker" || seen[wrong.LaunchID] != "" {
		t.Fatalf("wrong worker: %+v", got)
	}

	// Verify activity options and replay recorded history.
	hist, it := new(historypb.History), conn.GetWorkflowHistory(ctx, earlyID, "", false, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	for it.HasNext() {
		ev, err := it.Next()
		check(t, err)
		hist.Events = append(hist.Events, ev)
		if a, w := ev.GetActivityTaskScheduledEventAttributes(), workflow.DefaultAgentLimits(); a != nil && (a.GetTaskQueue().GetName() != qA || a.GetRetryPolicy().GetMaximumAttempts() != 1 || a.GetStartToCloseTimeout().AsDuration() != w.StartToClose || a.GetScheduleToCloseTimeout().AsDuration() != w.ScheduleToClose || a.GetHeartbeatTimeout().AsDuration() != w.Heartbeat) {
			t.Fatalf("attrs: %+v", a)
		}
	}

	rep := worker.NewWorkflowReplayer()
	rep.RegisterWorkflow(workflow.AgentLauncher)
	check(t, rep.ReplayWorkflowHistory(nil, hist))
}

func TestAgentSingleAttempt(t *testing.T) {
	t.Parallel()

	const secret = "SECRET-PROMPT-SENTINEL"

	rapid.Check(t, func(run *rapid.T) {
		mode := rapid.SampledFrom([]string{"ok", "bad-launch", "wrong-worker", "nil-runner", "not-started", "err", "timeout", "cancel", "missing-outcome", "nil-exit", "nonzero"}).Draw(run, "mode")
		l := agentLaunch("alpha", secret)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var calls atomic.Int32
		z, one := 0, 1
		outcomes := map[string]struct {
			r   workload.AgentResult
			err error
		}{
			"not-started":     {workload.AgentResult{}, errors.Join(workload.ErrNotStarted, errors.New(secret))},
			"err":             {workload.AgentResult{}, errors.New(secret)},
			"missing-outcome": {},
			"nil-exit":        {workload.AgentResult{Outcome: agentrun.Succeeded}, nil},
			"nonzero":         {workload.AgentResult{Outcome: agentrun.Succeeded, ExitCode: &one}, nil},
			"ok":              {workload.AgentResult{Outcome: agentrun.Succeeded, ExitCode: &z}, nil},
		}
		h := activities.AgentHarness{Worker: "alpha", Timeout: time.Second, Beat: time.Second, Run: func(rc context.Context, _ workload.AgentLaunch) (workload.AgentResult, error) {
			calls.Add(1)
			if mode == "timeout" {
				<-rc.Done()
				return workload.AgentResult{}, rc.Err()
			}
			if mode == "cancel" {
				cancel()
				return workload.AgentResult{}, context.Canceled
			}
			return outcomes[mode].r, outcomes[mode].err
		}}

		switch mode {
		case "bad-launch":
			l.Prompt = "-bad"
		case "wrong-worker":
			l.Worker = "beta"
		case "nil-runner":
			h.Run = nil
		case "timeout":
			h.Timeout = 5 * time.Millisecond
		}

		got, err := h.RunHarness(ctx, l)
		if err != nil || got.Worker != "alpha" || got.LaunchID != l.LaunchID || strings.Contains(got.Reason, secret) || calls.Load() > 1 || (mode == "ok") != (got.Outcome == agentrun.Succeeded) {
			run.Fatalf("%s: got=%+v err=%v calls=%d", mode, got, err, calls.Load())
		}
	})
}

func TestAgentTimeouts(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	srv := temporalserver.Start("test")
	defer srv.Stop()

	conn := srv.GetDefaultClient()
	limits := workflow.AgentLimits{StartToClose: 1500 * time.Millisecond, ScheduleToClose: 2 * time.Second, Heartbeat: time.Second}
	short := func(wc sdkworkflow.Context, l workload.AgentLaunch) (workload.AgentResult, error) { return workflow.RunAgent(wc, l, limits) }

	reg := worker.New(conn, workflow.WorkerQueue("ctl"), worker.Options{})
	reg.RegisterWorkflowWithOptions(short, sdkworkflow.RegisterOptions{Name: "ShortAgent"})
	check(t, reg.Start())
	defer reg.Stop()

	if conn.GetWorkflow(ctx, startAgent(t, ctx, conn, workflow.WorkerQueue("missing"), "t/empty", "ShortAgent", agentLaunch("missing", "empty"), 5*time.Second), "").Get(ctx, nil) == nil {
		t.Fatal("empty queue succeeded")
	}

	for name, beat := range map[string]time.Duration{"stalled": 100 * time.Millisecond, "silent": 5 * time.Second} {
		var calls atomic.Int32
		q := workflow.WorkerQueue(name)
		w := worker.New(conn, q, worker.Options{MaxHeartbeatThrottleInterval: 50 * time.Millisecond})
		w.RegisterWorkflowWithOptions(short, sdkworkflow.RegisterOptions{Name: "ShortAgent"})
		w.RegisterActivity(&activities.AgentHarness{Worker: name, Timeout: 10 * time.Second, Beat: beat, Run: func(ac context.Context, _ workload.AgentLaunch) (workload.AgentResult, error) {
			calls.Add(1)
			<-ac.Done()
			return workload.AgentResult{}, ac.Err()
		}})
		check(t, w.Start())
		err := conn.GetWorkflow(ctx, startAgent(t, ctx, conn, q, "t/"+name, "ShortAgent", agentLaunch(name, name), 5*time.Second), "").Get(ctx, nil)
		w.Stop()
		if err == nil || calls.Load() != 1 {
			t.Fatalf("%s: err=%v calls=%d", name, err, calls.Load())
		}
	}
}
