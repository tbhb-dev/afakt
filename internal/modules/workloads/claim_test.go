// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// A stream misses something if anyone said so, or if bytes didn't arrive.
func TestMissingOutput(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		previous, reported := rapid.Bool().Draw(run, "previous"), rapid.Bool().Draw(run, "reported")
		complete, expected := rapid.Int64Range(0, 3).Draw(run, "complete"),
			rapid.Int64Range(0, 3).Draw(run, "expected")

		want := previous || reported || expected > complete
		if worker.MissingOutput(previous, reported, complete, expected) != want {
			run.Fatalf("got %t", !want)
		}
	})
}

// What the host saw counts, and not the guest's exit code.
func TestVerdict(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		code    *int
		reason  string
		outcome string
		keeps   bool
	}{
		"success":           {new(0), "", worker.Succeeded, true},
		"a failure":         {new(3), "", worker.Failed, true},
		"nothing":           {nil, "", worker.Failed, false},
		"another reason":    {new(0), "out-of-memory", worker.Failed, true},
		"no program":        {nil, "image-not-found", worker.Failed, false},
		"a deadline":        {new(0), worker.DeadlineReason, worker.Failed, false},
		"a stop":            {new(0), worker.StoppedReason, worker.Stopped, false},
		"a loss":            {new(0), worker.LostReason, worker.Lost, false},
		"a lost exit of 1":  {new(1), worker.LostReason, worker.Lost, false},
		"stopped, no exit":  {nil, worker.StoppedReason, worker.Stopped, false},
		"killed, with code": {new(137), "out-of-memory", worker.Failed, true},
	} {
		var result worker.Result

		result.ExitCode, result.Reason = row.code, row.reason

		outcome, code := result.Verdict()
		if outcome != row.outcome || (code != nil) != (row.keeps && row.code != nil) {
			t.Errorf("%s: got %s with %v", name, outcome, code)
		}
	}
}
