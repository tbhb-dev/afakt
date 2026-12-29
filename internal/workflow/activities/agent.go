// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"cmp"
	"context"
	"time"

	"go.temporal.io/sdk/activity"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

const agentHeartbeat = 10 * time.Second

// AgentHarness serves RunHarness for one named worker.
type AgentHarness struct {
	Worker string
	Run    func(context.Context, agent.Launch) agent.Result
	Beat   time.Duration // Zero uses the production interval.
}

// RunHarness validates the launch against this worker and runs it once. AgentLauncher
// lets a prompt that's too large through, and this check refuses it.
func (a AgentHarness) RunHarness(
	ctx context.Context, launch agent.Launch,
) (agent.Result, error) {
	var result agent.Result

	result.LaunchID, result.Worker = launch.LaunchID, a.Worker
	result.Outcome = agent.Failed

	err := launch.Validate()

	switch {
	case err != nil:
		result.Reason, result.Stderr = agent.InvalidLaunch, err.Error()
	case launch.Worker != a.Worker:
		result.Reason = agent.WrongWorker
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

	return result, nil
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
