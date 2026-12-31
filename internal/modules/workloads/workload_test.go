// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Safety: only a whole ID in lowercase has a format, so no name or option passes as one.
func TestCommitFormat(t *testing.T) {
	t.Parallel()

	for commit, want := range map[string]string{
		strings.Repeat("a", 40): "sha1",
		strings.Repeat("0", 64): "sha256",
		strings.Repeat("a", 41): "",
		strings.Repeat("A", 40): "",
		"main":                  "",
		"":                      "",
	} {
		got := workloads.CommitFormat(commit)
		if got != want {
			t.Errorf("CommitFormat(%q) = %q, want %q", commit, got, want)
		}
	}
}

// Safety: a renamed constant keeps its value, which the store and the API have.
func TestStoredValues(t *testing.T) {
	t.Parallel()

	const lost, failed, succeeded = "lost", "failed", "succeeded"

	for _, pair := range [][2]string{
		{string(workloads.WorkloadActive), "active"},
		{string(workloads.WorkloadFinished), "finished"},
		{string(workloads.WorkloadTerminating), "terminating"},
		{string(workloads.WorkloadTerminated), "terminated"},
		{string(workloads.WorkloadLost), lost},
		{string(workloads.InstancePhaseWaiting), "waiting"},
		{string(workloads.InstancePhaseProvisioning), "provisioning"},
		{string(workloads.InstancePhaseRunning), "running"},
		{string(workloads.InstancePhaseStopping), "stopping"},
		{string(workloads.InstancePhaseSucceeded), succeeded},
		{string(workloads.InstancePhaseFailed), failed},
		{string(workloads.InstancePhaseLost), lost},
		{string(workloads.OutcomeSucceeded), succeeded},
		{string(workloads.OutcomeFailed), failed},
		{string(workloads.OutcomeStopped), "stopped"},
		{string(workloads.OutcomeLost), lost},
		{workloads.ResultSucceeded, succeeded},
		{workloads.ResultFailed, failed},
		{workloads.ResultStopped, "stopped"},
		{workloads.ResultLost, lost},
		{string(workloads.PhasePreparing), "preparing"},
		{string(workloads.PhaseStarting), "starting"},
		{string(workloads.PhaseRunning), "running"},
		{string(workloads.PhaseEnding), "ending"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("got %q, want %q", pair[0], pair[1])
		}
	}
}
