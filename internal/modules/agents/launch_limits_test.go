// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

// Safety: whenever a worker may take a launch, the launch ends with its whole working
// time and the cleanup before its workflow does, and none is taken after an hour.
func TestLaunchLimits(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		var launch agents.Launch

		launch.TimeLimitSeconds = rapid.IntRange(agents.MinTimeLimit, agents.MaxTimeLimit).
			Draw(trial, "limit")
		passed := rapid.OneOf(
			rapid.SampledFrom([]time.Duration{0, 59 * time.Minute, time.Hour, 61 * time.Minute}),
			rapid.Map(rapid.Int64Range(0, int64(4*time.Hour)),
				func(n int64) time.Duration { return time.Duration(n) }),
		).Draw(trial, "passed")

		work := time.Duration(launch.TimeLimitSeconds) * time.Second
		got := launch.Limits(passed)

		// The removal takes up to 30 seconds, and the look at what's left 5 more.
		if got.Work != work || got.Activity < work+35*time.Second ||
			got.Workflow != time.Hour+work+2*time.Minute ||
			got.Wait != max(time.Hour-passed, 0) ||
			got.Wait > 0 && passed+got.Wait+got.Activity > got.Workflow {
			trial.Fatalf("after %v: %+v", passed, got)
		}
	})
}
