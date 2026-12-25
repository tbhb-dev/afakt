// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"cmp"
	"context"
	"errors"
	"time"

	"go.temporal.io/sdk/activity"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	// DefaultAgentTimeout is the working deadline for one harness invocation.
	DefaultAgentTimeout = 5 * time.Minute
	// DefaultAgentHeartbeat is how often RunHarness records a Temporal heartbeat.
	DefaultAgentHeartbeat = 10 * time.Second
)

// AgentRunner executes one validated agent launch on the local worker.
type AgentRunner func(context.Context, workload.AgentLaunch) (workload.AgentResult, error)

// AgentHarness serves RunHarness for one named worker.
type AgentHarness struct {
	Worker        string
	Run           AgentRunner
	Timeout, Beat time.Duration // Zero uses the defaults.
}

// RunHarness validates launch against this worker and runs it once under a
// bounded context without returning raw errors or prompts.
func (a AgentHarness) RunHarness(ctx context.Context, launch workload.AgentLaunch) (workload.AgentResult, error) {
	reason := ""
	switch {
	case launch.Validate() != nil:
		reason = "invalid-launch"
	case launch.Worker != a.Worker:
		reason = "wrong-worker"
	case a.Run == nil:
		reason = "runner-unavailable"
	}
	if reason != "" {
		return workload.AgentResult{LaunchID: launch.LaunchID, Worker: a.Worker, Outcome: agentrun.Failed, Reason: reason}, nil //nolint:exhaustruct_v5 // Early refusal.
	}

	stopBeat := startHeartbeat(ctx, cmp.Or(a.Beat, DefaultAgentHeartbeat))
	defer stopBeat()

	workCtx, cancel := context.WithTimeout(ctx, cmp.Or(a.Timeout, DefaultAgentTimeout))
	defer cancel()

	got, err := a.Run(workCtx, launch)
	got.LaunchID, got.Worker = launch.LaunchID, a.Worker

	return normalizeAgentResult(got, err, ctx, workCtx), nil
}

func normalizeAgentResult(got workload.AgentResult, err error, parent, work context.Context) workload.AgentResult {
	switch {
	case err != nil && got.Outcome != "" && got.Outcome != agentrun.Succeeded:
		got.Reason = cmp.Or(got.Reason, string(got.Outcome))
	case err != nil && errors.Is(work.Err(), context.DeadlineExceeded) && parent.Err() == nil:
		got.Outcome, got.Reason = agentrun.TimedOut, "timed-out"
	case err != nil && parent.Err() != nil:
		got.Outcome, got.Reason = agentrun.Failed, "cancelled"
	case err != nil && errors.Is(err, workload.ErrNotStarted):
		got.Outcome, got.Reason = agentrun.Failed, "not-started"
	case err != nil:
		got.Outcome, got.Reason = agentrun.Lost, "runner-failed"
	case got.Outcome == agentrun.Succeeded && got.ExitCode == nil:
		got.Outcome, got.Reason = agentrun.Lost, "missing-exit-code"
	case got.Outcome == agentrun.Succeeded && *got.ExitCode != 0:
		got.Outcome, got.Reason = agentrun.Failed, "nonzero-exit"
	case got.Outcome == agentrun.Succeeded:
		got.Reason = ""
	case got.Outcome == "":
		got.Outcome, got.Reason = agentrun.Lost, "missing-outcome"
	default:
		got.Reason = cmp.Or(got.Reason, string(got.Outcome))
	}

	return got
}

func startHeartbeat(ctx context.Context, interval time.Duration) func() {
	if !activity.IsActivity(ctx) {
		return func() {}
	}

	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				activity.RecordHeartbeat(ctx)
			}
		}
	}()

	return func() { close(stop); <-done }
}
