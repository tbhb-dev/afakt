// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentlaunches_test

import (
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker/agentlaunches"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

type registered struct{ workflows, activities []any }

func (r *registered) RegisterWorkflow(wf any) { r.workflows = append(r.workflows, wf) }

func (r *registered) RegisterActivity(act any) { r.activities = append(r.activities, act) }

// A worker's launches stay on the queue agents/NAME, with the one workflow and harness.
func TestWork(t *testing.T) {
	t.Parallel()

	var harness activities.AgentHarness

	harness.Worker = "alpha"
	work := agentlaunches.Work(&harness)

	var got registered

	work.Register(&got)

	if work.Queue != "agents/alpha" || len(got.workflows) != 1 || len(got.activities) != 1 ||
		reflect.ValueOf(got.workflows[0]).Pointer() !=
			reflect.ValueOf(workflow.AgentLauncher).Pointer() ||
		got.activities[0] != any(&harness) {
		t.Errorf("queue %q, registered %v", work.Queue, got)
	}
}
