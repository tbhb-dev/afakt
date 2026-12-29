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

	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	agentHeartbeat = 10 * time.Second
	removalCheck   = 5 * time.Second
)

// AgentHarness serves RunHarness for one named worker. View looks up local
// workloads by ID and returns an error matching [os.ErrNotExist] for an absent ID.
type AgentHarness struct {
	Worker string
	Run    func(context.Context, agent.Launch) agent.Result
	View   func(context.Context, string) (workload.LocalView, error)
	Log    *slog.Logger
	Beat   time.Duration // Zero uses the production interval.
}

// RunHarness validates the launch against this worker and runs it once.
func (a AgentHarness) RunHarness(
	ctx context.Context, launch agent.Launch,
) (agent.Result, error) {
	var result agent.Result

	result.LaunchID, result.Worker = launch.LaunchID, a.Worker
	result.Outcome = agent.Failed

	err := launch.Validate()

	switch {
	case err != nil:
		result.Reason, result.Stderr = "invalid-launch", err.Error()
	case launch.Worker != a.Worker:
		result.Reason = "wrong-worker"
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

	work, cancel := context.WithTimeout(ctx, launch.Limits(0).Work)
	defer cancel()

	result = a.Run(work, launch)
	result.LaunchID, result.Worker = launch.LaunchID, a.Worker

	a.checkRemoval(ctx, &result)

	return result, nil
}

// checkRemoval marks the reason of a run whose workload it can't confirm to be gone.
func (a AgentHarness) checkRemoval(ctx context.Context, result *agent.Result) {
	if result.WorkloadID == "" ||
		(result.Outcome != agent.TimedOut && result.Outcome != agent.Lost) {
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
	default:
		return
	}

	result.Reason += "-workload-may-still-run"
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
