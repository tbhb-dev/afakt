// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

// What the host saw counts, and not the guest's exit code.
func TestVerdict(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		code    *int
		reason  string
		outcome string
		keeps   bool
	}{
		"success":           {new(0), "", workloads.ResultSucceeded, true},
		"a failure":         {new(3), "", workloads.ResultFailed, true},
		"nothing":           {nil, "", workloads.ResultFailed, false},
		"another reason":    {new(0), "out-of-memory", workloads.ResultFailed, true},
		"no program":        {nil, "image-not-found", workloads.ResultFailed, false},
		"a deadline":        {new(0), workloads.DeadlineReason, workloads.ResultFailed, false},
		"a stop":            {new(0), workloads.StoppedReason, workloads.ResultStopped, false},
		"a loss":            {new(0), workloads.LostReason, workloads.ResultLost, false},
		"a lost exit of 1":  {new(1), workloads.LostReason, workloads.ResultLost, false},
		"stopped, no exit":  {nil, workloads.StoppedReason, workloads.ResultStopped, false},
		"killed, with code": {new(137), "out-of-memory", workloads.ResultFailed, true},
	} {
		var result workloads.Result

		result.ExitCode, result.Reason = row.code, row.reason

		outcome, code := result.Verdict()
		if outcome != row.outcome || (code != nil) != (row.keeps && row.code != nil) {
			t.Errorf("%s: got %s with %v", name, outcome, code)
		}
	}
}
