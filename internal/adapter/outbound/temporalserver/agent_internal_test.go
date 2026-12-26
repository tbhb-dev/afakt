// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/api/serviceerror"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestAgentResultIdentity(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		const unknown = "unknown"

		ids := rapid.SliceOfN(rapid.SampledFrom([]string{"alpha", "beta", unknown}), 3, 10).
			Draw(trial, "reads")

		for _, launchID := range ids {
			recorded := rapid.SampledFrom([]string{"alpha", "beta"}).Draw(trial, "recorded result")

			var result workload.AgentResult

			result.LaunchID, result.Stdout, result.ExitCode = recorded, recorded, new(int)
			result.Outcome = agentrun.Succeeded

			var failure error

			if launchID == unknown {
				failure = serviceerror.NewNotFound("missing history")
			}

			got, err := agentResult(launchID, result, failure)
			switch {
			case launchID == unknown && errors.Is(err, workload.ErrLaunchNotFound):
			case launchID == recorded && err == nil && got == result:
			case recorded != launchID && launchID != unknown && err == nil && got.LaunchID == launchID && got.Stdout == "" && got.Outcome == agentrun.Lost:
			default:
				trial.Fatalf("read %q got %+v, %v", launchID, got, err)
			}
		}
	})
}

func TestAgentResultWait(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		delta := time.Duration(rapid.IntRange(-1, 1).Draw(trial, "completion")) * time.Millisecond
		silent := rapid.Bool().Draw(trial, "silent")

		synctest.Test(t, func(t *testing.T) { checkResultWait(t, delta, silent) })
	})
}

func checkResultWait(t *testing.T, delta time.Duration, silent bool) {
	t.Helper()

	start := time.Now()
	ready := start.Add(2*time.Second + delta)
	get := func(ctx context.Context, result *workload.AgentResult) error {
		select {
		case <-time.After(time.Until(ready)):
			result.LaunchID, result.Outcome, result.ExitCode = "id", agentrun.Succeeded, new(int)

			return nil
		case <-ctx.Done():
			return serviceerror.NewDeadlineExceeded("poll expired")
		}
	}
	probe := func(ctx context.Context) (bool, error) {
		if silent && time.Now().Before(ready) {
			<-ctx.Done()
		}

		return time.Now().Before(ready), errors.Join(ctx.Err())
	}

	want := workload.ErrLaunchPending
	if silent {
		want = workload.ErrLaunchUnavailable
	}

	got, err := readResult(t.Context(), "id", get, probe)
	if time.Since(start) > 2*time.Second || (!silent && delta < 0 && got.Outcome != agentrun.Succeeded) ||
		((silent || delta > 0) && !errors.Is(err, want)) {
		t.Fatalf("after %v got %+v, %v", time.Since(start), got, err)
	}

	<-time.After(time.Until(ready))

	got, err = readResult(t.Context(), "id", get, probe)
	if err != nil || got.Outcome != agentrun.Succeeded {
		t.Fatalf("repeated read: %+v, %v", got, err)
	}
}
