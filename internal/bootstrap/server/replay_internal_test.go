// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"testing"

	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/workflow"
)

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowReplay(t *testing.T) {
	t.Parallel()

	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(workflow.WorkloadCreate)

	for _, name := range []string{"create", "create-failed"} {
		requireOK(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/"+name+".json"))
	}
}
