// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errStaleEvent = errors.New("stale event")

// ExecStore is the contract for a lease-fenced command and its durable event.
type ExecStore[S any] interface {
	OutboxStore[S]
	InsertExec(ctx context.Context, owner workload.Owner, record workload.Exec) error
	ReadExec(ctx context.Context, identifier string) (workload.Exec, error)
	UpdateExecState(
		ctx context.Context,
		owner workload.Owner,
		identifier string,
		from workload.ExecState,
		next workload.ExecOutcome,
	) error
}

// Execs tests the exec lifecycle and rejection of a superseded owner.
func Execs[S ExecStore[S]](t *testing.T, store, writer S) {
	t.Helper()

	ctx := t.Context()
	now := time.Now()

	var spec workload.WorkloadSpec

	resource := workload.Resource{
		Workload:  workload.NewWorkload(workload.NewID(now), "", spec, 1),
		ProjectID: typeid.New("project", now),
		Type:      "empty",
		Revision:  1,
	}
	must(t, store.InsertWorkload(ctx, resource))
	owner := resource.Workload.Owner()

	var record workload.Exec

	record.ID, record.WorkloadID = typeid.New("workload_exec", now), owner.WorkloadID
	record.AgentLaunchID = typeid.New("agent_launch", now)
	record.Container, record.DebugContainerID = "debug", typeid.New("debug_container", now)
	record.SpecDocument, record.TraceID = `{}`, "trace"
	record.Outcome.State = workload.ExecStarting

	must(t, store.InsertExec(ctx, owner, record))
	checkExec(t, store, record, false)

	empty := record
	empty.ID, empty.Container = typeid.New("workload_exec", now), "workload"
	empty.AgentLaunchID, empty.DebugContainerID = "", ""
	must(t, store.InsertExec(ctx, owner, empty))
	checkExec(t, store, empty, false)

	must(
		t,
		writer.UpdateWorkloadState(
			ctx,
			owner,
			workload.WorkloadProvisioning,
			workload.WorkloadProvisioning,
			owner.Generation+1,
		),
	)
	checkStaleExec(t, store, owner, record, resource.ProjectID)
	owner.Generation++

	checkExecOutcome(t, store, writer, owner, record)
}

func checkExecOutcome[S ExecStore[S]](
	t *testing.T,
	store, writer S,
	owner workload.Owner,
	record workload.Exec,
) {
	t.Helper()

	ctx := t.Context()

	record.Outcome.State = workload.ExecRunning
	must(t, store.UpdateExecState(ctx, owner, record.ID, workload.ExecStarting, record.Outcome))
	checkExec(t, store, record, false)

	code := 7
	record.Outcome.State, record.Outcome.ExitCode = workload.ExecExited, &code

	must(t, writer.UpdateExecState(ctx, owner, record.ID, workload.ExecRunning, record.Outcome))
	checkExec(t, store, record, true)

	var running workload.ExecOutcome

	running.State = workload.ExecRunning

	err := store.UpdateExecState(ctx, owner, record.ID, workload.ExecExited, running)
	if !errors.Is(err, workload.ErrTransition) {
		t.Fatalf("terminal exec changed: %v", err)
	}
}

func checkStaleExec[S ExecStore[S]](
	t *testing.T,
	store S,
	owner workload.Owner,
	record workload.Exec,
	project string,
) {
	t.Helper()

	ctx := t.Context()
	message := port.OutboxMessage{
		ID:            typeid.New("outbox_message", time.Now()),
		Subject:       "afakt.events." + project + ".workload_exec." + record.ID,
		EventDocument: `{}`,
	}

	var running workload.ExecOutcome

	running.State = workload.ExecRunning

	err := store.WithOutbox(ctx, message, func(tx S) error {
		return tx.UpdateExecState(ctx, owner, record.ID, workload.ExecStarting, running)
	})
	if !errors.Is(err, workload.ErrStaleGeneration) {
		t.Fatalf("stale exec write: %v", err)
	}

	checkExec(t, store, record, false)

	claim, err := store.PublishOutbox(ctx, func(port.OutboxMessage) error { return errStaleEvent })
	must(t, err)

	if claim {
		t.Fatal("stale write added an event")
	}
}

func checkExec[S ExecStore[S]](t *testing.T, store S, want workload.Exec, ended bool) {
	t.Helper()

	actual, err := store.ReadExec(t.Context(), want.ID)
	must(t, err)

	if actual.CreatedAt.IsZero() || actual.UpdatedAt.Before(actual.CreatedAt) ||
		ended == actual.EndedAt.IsZero() {
		t.Fatalf("invalid exec timestamps: %+v", actual)
	}

	want.CreatedAt, want.UpdatedAt, want.EndedAt = actual.CreatedAt, actual.UpdatedAt, actual.EndedAt
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("exec: got %+v, want %+v", actual, want)
	}
}
