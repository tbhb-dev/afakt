// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// The ordinary use through the server's use cases: a worker claims a reserved
// instance and sends its output, a person reads that and stops the instance, and the
// worker confirms the end. Run it with -test.v to see each step.
func TestOrdinaryUse(t *testing.T) {
	t.Parallel()

	const said = "hello from the workload\n"

	store := newStored()
	deps := app.Deps{Store: store, Content: newShelf()}
	claimsOf, reports := app.NewClaims(deps), app.NewReportService(deps, "test")
	output, reader := app.NewContentService(deps, projectID, time.Now), app.NewWorkloadReader(deps)
	ctx := t.Context()
	show := showInstance(t, store.memory)

	answer, err := claimsOf.Claim(ctx, holder())
	show("worker claims", err)

	if answer.Receipt.Control != 1 {
		t.Fatalf("no receipt: %+v, %v", answer, err)
	}

	t.Logf("  receipt: control=%d run=%d stopped=%t",
		answer.Receipt.Control, answer.Receipt.Run, answer.Receipt.Stopped)

	_, err = output.StoreOutput(ctx, part(0, said), strings.NewReader(said))
	show("worker sends output", err)

	var query workloads.OutputQuery

	query.ProjectID, query.WorkloadID, query.InstanceID = projectID, "a", "s"
	query.Stream, query.Size = workloads.Stdout, 100

	slice, err := output.ReadOutput(ctx, query)
	show("output is read", err)
	t.Logf("  read %q", slice.Data)

	if string(slice.Data) != said {
		t.Errorf("read %q, %v", slice.Data, err)
	}

	err = reports.StopInstance(ctx, projectID, "a", "s", workloads.Terminate, time.Second)
	show("it is stopped", err)

	again, err := claimsOf.Claim(ctx, holder())
	t.Logf("  repeated claim: stopped=%t err=%v", again.Receipt.Stopped, err)

	if !again.Receipt.Stopped {
		t.Errorf("the worker doesn't learn of the stop: %+v, %v", again, err)
	}

	var result workloads.Result

	result.Reason, result.Stdout.Size = workloads.StoppedReason, slice.End
	err = claimsOf.ConfirmEnd(ctx,
		workloads.EndReport{Claim: holder(), Result: result, CreationMarker: true})
	show("worker confirms the end", err)

	wantStoppedEnd(t, store.memory)

	record, err := reader.GetWorkload(ctx, projectID, "a")
	t.Logf("  workload: state=%s worker=%s err=%v", record.State, record.WorkerID, err)
	assertInOrder(t, store.memory)
}

// showInstance logs how the instance s is after a step.
func showInstance(t *testing.T, store *memory) func(step string, err error) {
	t.Helper()

	return func(step string, err error) {
		instance := store.instance("s")
		t.Logf("%-24s err=%v state=%s outcome=%q stdout=%s",
			step, err, instance.State, instance.Outcome, instance.Stdout.State())
	}
}

func wantStoppedEnd(t *testing.T, store *memory) {
	t.Helper()

	ended := store.instance("s")
	if ended.State != workloads.InstanceEnded || ended.Outcome != workloads.OutcomeStopped ||
		ended.Stdout.State() != workloads.StreamComplete {
		t.Errorf("ended as %+v", ended.Instance)
	}
}
