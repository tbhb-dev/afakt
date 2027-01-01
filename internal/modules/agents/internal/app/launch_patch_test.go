// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// patches has one patch, of one instance of one workload.
type patches struct{ err error }

func (p patches) ReadPatch(_ context.Context, workload, instance string) ([]byte, error) {
	if workload != workloadID || instance != instanceID {
		return nil, workloads.ErrWorkloadNotFound
	}

	return []byte("diff"), p.err
}

// A launch gives its patch only with a result that names one, and otherwise says why not.
func TestPatch(t *testing.T) {
	t.Parallel()

	stored := &workloads.PatchRef{Size: 4, Digest: "d"}

	for name, test := range map[string]struct {
		outcome    agents.Outcome // Empty while the launch runs.
		reason     string
		repository bool
		patch      *workloads.PatchRef
		read, want error
	}{
		"stored":           {agents.Succeeded, "", true, stored, nil, nil},
		"of a failed run":  {agents.Failed, "harness-failed", true, stored, nil, nil},
		"unreadable":       {agents.Succeeded, "", true, stored, errStore, errStore},
		"no repository":    {agents.Succeeded, "", false, nil, nil, agents.ErrNoRepository},
		"none to come":     {"", "", false, nil, nil, agents.ErrNoRepository},
		"running":          {"", "", true, nil, nil, agents.ErrPatchPending},
		"too large":        {agents.Failed, "patch-too-large", true, nil, nil, agents.ErrPatchTooLarge},
		"missing":          {agents.Failed, "patch-missing", true, nil, nil, agents.ErrPatchMissing},
		"no word of it":    {agents.Failed, "harness-failed", true, nil, nil, agents.ErrPatchMissing},
		"nobody knows how": {agents.Lost, "exit-unknown", true, nil, nil, agents.ErrPatchLost},
	} {
		var record agents.LaunchRecord

		record.Launch = asked()
		record.Launch.LaunchID, record.WorkloadID, record.InstanceID = launchID, workloadID, instanceID
		record.Result.LaunchID, record.Result.Outcome = launchID, test.outcome
		record.Result.Reason, record.Result.Patch = test.reason, test.patch

		if test.repository {
			record.Launch.Workspace = new(workloads.JobWorkspace)
		}

		launches := service(newMemory(record), new(profiles), new(workflows))
		launches.Patches = patches{err: test.read}

		got, err := launches.Patch(t.Context(), launchID)
		if !errors.Is(err, test.want) || (test.want == nil) != (string(got) == "diff") {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}

	for _, id := range []string{"agent_launch_01kc000000e008000000000009", "../" + launchID} {
		_, err := service(newMemory(), new(profiles), new(workflows)).Patch(t.Context(), id)
		if !errors.Is(err, agents.ErrLaunchNotFound) {
			t.Errorf("%s: %v", id, err)
		}
	}
}
