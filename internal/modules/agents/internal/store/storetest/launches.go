// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest has the contract of the module's store, which runs on SQLite and on
// PostgreSQL.
package storetest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	project      = "project_01kc000000e008000000000001"
	otherProject = "project_01kc000000e008000000000002"
	first        = "agent_launch_01kc000000e008000000000001"
	second       = "agent_launch_01kc000000e008000000000002"
	workloadID   = "workload_01kc000000e008000000000003"
	instanceID   = "workload_instance_01kc000000e008000000000004"
	workerID     = "worker_01kc000000e008000000000005"
	digestDigits = 64
	exitCode     = 3
	patchSize    = 4812
	digest       = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// Launches checks the store of launches. store and writer are on one empty database.
func Launches(t *testing.T, store, writer app.Store) {
	t.Helper()

	older := record(first)
	older.Launch.HarnessSettings.AllowedCommands = []agents.AllowedCommand{}
	older.Launch.Prompt = "“quoted” — ✓\n\t\x01"
	older.Launch.Model, older.Launch.Effort = "opus[1m]", "max"
	older.TraceParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	newer := record(second)

	must(t, insert(t.Context(), store, newer))
	must(t, insert(t.Context(), store, older))

	if insert(t.Context(), store, older) == nil {
		t.Error("a second launch of one ID")
	}

	check(t, writer, older)
	check(t, writer, newer)
	missing(t, writer)
	unended(t, writer, project, first, second)
	unended(t, writer, otherProject)

	must(t, store.SetLaunchWorkload(t.Context(), first, workloadID, instanceID))

	older.WorkloadID, older.InstanceID = workloadID, instanceID
	check(t, writer, older)
	checkBinding(t, writer, older)

	older.Result = end(t, store, writer, older)
	check(t, writer, older)
	unended(t, writer, project, second)
	emptyPatch(t, store, writer)

	// A launch can end without a workload, a worker, or an exit status, with a message.
	lost := result(second)
	lost.Outcome, lost.Reason, lost.Message = agents.Lost, "exit-unknown", "no worker answer"

	ends(t, store, lost, true)

	newer.Result = lost
	check(t, writer, newer)
	unended(t, writer, project)
	checkOtherBindings(t, store, writer, older)
}

// insert records a launch with a task of its own, as a submission does.
func insert(ctx context.Context, store app.Store, record agents.LaunchRecord) error {
	var task agents.Task

	task.AgentID, task.ProjectID = record.AgentID, record.ProjectID
	task.LaunchID, task.CreatedAt = record.Launch.LaunchID, record.CreatedAt

	return store.InTx(ctx, func(ctx context.Context) error {
		err := store.InsertLaunch(ctx, record)
		if err != nil {
			return err
		}

		return store.InsertTask(ctx, task)
	})
}

func record(launchID string) agents.LaunchRecord {
	launch := agents.Launch{
		LaunchID: launchID, Harness: agents.Claude, LLMProfile: "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", digestDigits), Prompt: "go",
		TimeLimitSeconds: agents.MinTimeLimit,
	}

	return agents.LaunchRecord{
		ProjectID: project, Launch: launch,
		AgentID:   strings.Replace(launchID, "agent_launch_", "agent_", 1),
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC), WorkloadID: "", InstanceID: "",
		TraceParent: "", Result: result(""),
	}
}

func checkBinding(t *testing.T, store app.Store, record agents.LaunchRecord) {
	t.Helper()

	got, err := store.LaunchForInstance(t.Context(), record.ProjectID, record.InstanceID)
	must(t, err)

	if got.AgentID != record.AgentID || got.LaunchID != record.Launch.LaunchID {
		t.Errorf("read %+v, want agent %q and launch %q",
			got, record.AgentID, record.Launch.LaunchID)
	}
}

func checkOtherBindings(t *testing.T, store, reader app.Store, ended agents.LaunchRecord) {
	t.Helper()

	const (
		earlier = "workload_instance_01kc000000e008000000000003"
		later   = "workload_instance_01kc000000e008000000000005"
	)

	noBinding(t, reader, project, earlier)
	noBinding(t, reader, project, later)
	noBinding(t, reader, otherProject, instanceID)

	_, err := reader.LaunchForInstance(t.Context(), project, "not-an-instance")
	if err == nil || errors.Is(err, agents.ErrLaunchNotFound) {
		t.Errorf("malformed instance lookup: %v", err)
	}

	next := record("agent_launch_01kc000000e008000000000007")
	must(t, insert(t.Context(), store, next))

	if store.SetLaunchWorkload(t.Context(), next.Launch.LaunchID, workloadID, instanceID) == nil {
		t.Error("a second launch claimed the same instance")
	}

	must(t, store.SetLaunchWorkload(t.Context(), next.Launch.LaunchID, workloadID, later))
	next.WorkloadID, next.InstanceID = workloadID, later
	checkBinding(t, reader, next)
	checkBinding(t, reader, ended)
}

func noBinding(t *testing.T, store app.Store, projectID, instance string) {
	t.Helper()

	var none agents.LaunchIdentity

	got, err := store.LaunchForInstance(t.Context(), projectID, instance)
	if got != none || !errors.Is(err, agents.ErrLaunchNotFound) {
		t.Errorf("lookup for %s in %s: %+v, %v", instance, projectID, got, err)
	}
}

// result is one without an outcome or anything else of an end.
func result(launchID string) agents.Result {
	return agents.Result{
		LaunchID: launchID, Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
		Stdout: "", Stderr: "", Reason: "",
	}
}

// end ends a launch with a result, whose output has bytes that aren't text. The first
// result stays, and the launch's workload too. Only the first call says that it ended it,
// so a repeated call records nothing.
func end(
	t *testing.T, store, writer app.Store, ended agents.LaunchRecord,
) agents.Result {
	t.Helper()

	result := agents.Result{
		LaunchID: ended.Launch.LaunchID, Worker: workerID, WorkloadID: ended.WorkloadID,
		Outcome: agents.Failed, ExitCode: new(exitCode), Stdout: "a\x00b\xff", Stderr: "warned",
		Reason: "harness-failed", Patch: &workloads.PatchRef{Size: patchSize, Digest: digest},
	}
	ends(t, store, result, true)

	late := result
	late.Outcome, late.Reason, late.Stdout = agents.Succeeded, "", "late"
	ends(t, writer, late, false)
	must(t, writer.SetLaunchWorkload(t.Context(), ended.Launch.LaunchID,
		"workload_01kc000000e008000000000009", "workload_instance_01kc000000e008000000000009"))

	return result
}

// ends checks whether a call of EndLaunch is the one that ended the launch.
func ends(t *testing.T, store app.Store, result agents.Result, want bool) {
	t.Helper()

	ended, err := store.EndLaunch(t.Context(), result)
	must(t, err)

	if ended != want {
		t.Errorf("%s: ended %t, want %t", result.Outcome, ended, want)
	}
}

// An empty patch has the size 0, and isn't the same as none.
func emptyPatch(t *testing.T, store, writer app.Store) {
	t.Helper()

	unchanged := record("agent_launch_01kc000000e008000000000006")
	must(t, insert(t.Context(), store, unchanged))

	unchanged.Result = result(unchanged.Launch.LaunchID)
	unchanged.Result.Outcome = agents.Succeeded
	unchanged.Result.Patch = &workloads.PatchRef{Size: 0, Digest: digest}
	ends(t, store, unchanged.Result, true)
	check(t, writer, unchanged)
}

func check(t *testing.T, store app.Store, want agents.LaunchRecord) {
	t.Helper()

	got, err := store.GetLaunch(t.Context(), project, want.Launch.LaunchID)
	must(t, err)

	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("created at %v, want %v", got.CreatedAt, want.CreatedAt)
	}

	got.CreatedAt = want.CreatedAt
	if !want.Ended() {
		want.Result = result("") // A running launch has nothing of an end.
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

// Safety: a launch is read only by its own ID, in its own project.
func missing(t *testing.T, store app.Store) {
	t.Helper()

	for name, read := range map[string]func(context.Context) error{
		"another ID": func(ctx context.Context) error {
			_, err := store.GetLaunch(ctx, project, "agent_launch_01kc000000e008000000000009")

			return err
		},
		"another project": func(ctx context.Context) error {
			_, err := store.GetLaunch(ctx, otherProject, first)

			return err
		},
	} {
		err := read(t.Context())
		if !errors.Is(err, agents.ErrLaunchNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func unended(t *testing.T, store app.Store, projectID string, want ...string) {
	t.Helper()

	got, err := store.UnendedLaunches(t.Context(), projectID)
	must(t, err)

	if !slices.Equal(got, want) {
		t.Errorf("unended %v, want %v", got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
