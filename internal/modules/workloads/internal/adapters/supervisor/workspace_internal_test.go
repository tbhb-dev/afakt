// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

// takeRecord keeps the body of a record of a workspace, as the server does.
func (fixture *world) takeRecord(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(request.Body)
	if err != nil || request.Method != http.MethodPost ||
		request.Header.Get("Authorization") != "Bearer "+workloadapitest.Token {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	fixture.recorded <- string(body)

	writer.WriteHeader(http.StatusNoContent)
}

type testGuest struct {
	guestapi.Operations

	created     chan workloads.GuestContainer
	started     chan struct{} // has one value for each start
	exited      chan struct{}
	output      *testOutput
	input       *testInput
	connections chan *testConnection
	accepted    chan *testConnection

	// What the guest answers to workspace.hydrate, and what it was asked.
	workspace workloads.WorkspaceStatus
	refusal   error
	hydrated  chan workloads.GuestHydration

	// diff is what the guest does for a patch.
	//exhaustruct:optional
	diff func(from string, out io.Writer) error
}

func (g *testGuest) Diff(
	_ context.Context, from string, out io.Writer,
) (workloads.GuestDiff, error) {
	var left workloads.GuestDiff

	return left, g.diff(from, out)
}

func (g *testGuest) Task(context.Context, string, int64) (workloads.GuestTask, error) {
	var process testProcess

	process.exited, process.input = g.exited, g.input

	return workloads.GuestTask{Process: process, Output: g.output}, nil
}

func (g *testGuest) Hydrate(
	_ context.Context, request workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	g.hydrated <- request

	return g.workspace, g.refusal
}

// The guest hydrates the workspace before the container, and the server hears
// what it started with.
func TestSuperviseWithRepository(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: "https://example.test/widgets.git", Ref: "v1", Branch: "agent/fix",
		CreateBranch: true,
	}}
	fixture.guest.workspace = workloads.WorkspaceStatus{
		Commit: strings.Repeat("a", 40), Branch: "agent/fix",
	}

	var started string

	instance.Hydrated = func(commit string) { started = commit }

	booted, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || booted == nil || started != fixture.guest.workspace.Commit {
		t.Fatalf("started from %q, %v", started, err)

		return
	}

	t.Cleanup(booted.Close)

	verifyHydration(t, receive(ctx, t, fixture.guest.hydrated), *instance.Receipt.Workspace.Git)
	verifyRecord(t, receive(ctx, t, fixture.recorded), fixture.guest.workspace.Commit)
}

// verifyHydration checks what the guest was asked to put into the workspace.
func verifyHydration(t *testing.T, asked *workloads.GuestHydration, wanted workloads.JobGit) {
	t.Helper()

	if asked == nil || asked.Git == nil || *asked.Git != wanted || asked.UID != 1000 ||
		asked.GID != 1000 || !slices.Contains(asked.Names, egress.ModelName) {
		t.Fatalf("the guest was asked for %+v", asked)
	}
}

// verifyRecord checks what the server heard of the workspace.
func verifyRecord(t *testing.T, recorded *string, commit string) {
	t.Helper()

	if recorded == nil {
		t.Fatal("the server heard of no workspace")

		return
	}

	for _, want := range []string{`"commit":"` + commit + `"`, `"branch":"agent/fix"`} {
		if !strings.Contains(*recorded, want) {
			t.Errorf("the record %s lacks %s", *recorded, want)
		}
	}
}

// Safety: a workspace that didn't get its files starts no container.
func TestSuperviseRefusedRepository(t *testing.T) {
	t.Parallel()

	for reason, want := range map[string]string{
		"repository_refused": workloads.RepositoryRefusedReason,
		"ref_not_found":      workloads.RefNotFoundReason,
		"branch_not_found":   workloads.BranchNotFoundReason,
		"commit_not_found":   workloads.CommitNotFoundReason,
		"workspace_full":     workloads.WorkspaceFullReason,
	} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newWorld(t, realProxy)
			instance := fixture.instance(ctx, http.StatusOK)
			instance.Receipt.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
				Repository: "https://example.test/widgets.git", Ref: "", Branch: "",
				CreateBranch: false,
			}}
			fixture.guest.refusal = &workloads.GuestError{
				Kind: workloads.GuestFailedPrecondition, Reason: reason, Err: errFixtureSite,
			}

			booted, err := fixture.supervisor.Supervise(ctx, instance)
			if booted != nil {
				t.Cleanup(booted.Close)
			}

			refused, found := errors.AsType[*workloads.WorkspaceError](err)
			if booted != nil || !found || refused.Reason != want {
				t.Fatalf("Supervise = %v, want the reason %s", err, want)
			}

			if len(fixture.guest.created) != 0 || len(fixture.recorded) != 0 {
				t.Error("a refused workspace got a container or a record")
			}
		})
	}
}
