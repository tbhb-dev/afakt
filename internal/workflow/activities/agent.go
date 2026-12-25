// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"go.temporal.io/sdk/activity"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	agentTimeout   = 5 * time.Minute
	agentHeartbeat = 10 * time.Second
	removalCheck   = 5 * time.Second
)

// AgentHarness serves RunHarness for one named worker. View looks up local
// workloads by ID and returns an error matching [os.ErrNotExist] for an absent ID.
type AgentHarness struct {
	Worker string
	Run    func(context.Context, workload.AgentLaunch) workload.AgentResult
	View   func(context.Context, string) (workload.LocalView, error)
	Log    *slog.Logger
	Beat   time.Duration // Zero uses the production interval.
}

// RunHarness validates the launch against this worker and runs it once.
func (a AgentHarness) RunHarness(
	ctx context.Context,
	launch workload.AgentLaunch,
) (workload.AgentResult, error) {
	var result workload.AgentResult

	result.LaunchID, result.Worker = launch.LaunchID, a.Worker
	result.Outcome = agentrun.Failed

	switch {
	case launch.Validate() != nil:
		result.Reason = "invalid-launch"
	case launch.Worker != a.Worker:
		result.Reason = "wrong-worker"
	case a.Run == nil || a.View == nil:
		result.Reason = "runner-unavailable"
	}

	if result.Reason != "" {
		return result, nil
	}

	if activity.IsActivity(ctx) {
		beatCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})

		go beatAgent(beatCtx, cmp.Or(a.Beat, agentHeartbeat), done)

		defer func() {
			stop()
			<-done
		}()
	}

	work, cancel := context.WithTimeout(ctx, agentTimeout)
	defer cancel()

	result = a.Run(work, launch)
	result.LaunchID, result.Worker = launch.LaunchID, a.Worker

	if result.Reason == "workload-not-started" {
		log := cmp.Or(a.Log, slog.Default()).With("launch", result.LaunchID)
		log.WarnContext(ctx, "agent launch failed to start", "reason", result.Reason)
		result.Reason = "launch-failed"
	}

	a.checkRemoval(ctx, result)

	return result, nil
}

func (a AgentHarness) checkRemoval(ctx context.Context, result workload.AgentResult) {
	if result.WorkloadID == "" ||
		(result.Outcome != agentrun.TimedOut && result.Outcome != agentrun.Lost) {
		return
	}

	probe, stop := context.WithTimeout(context.WithoutCancel(ctx), removalCheck)
	defer stop()

	view, err := a.View(probe, result.WorkloadID)
	log := cmp.Or(a.Log, slog.Default()).With("workload", result.WorkloadID)

	switch {
	case err == nil:
		log.WarnContext(probe, "agent workload remains after launch")
	case view.ID != "" || !errors.Is(err, os.ErrNotExist):
		log.WarnContext(probe, "agent workload removal could not be confirmed")
	}
}

func beatAgent(ctx context.Context, interval time.Duration, done chan<- struct{}) {
	defer close(done)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		activity.RecordHeartbeat(ctx)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
