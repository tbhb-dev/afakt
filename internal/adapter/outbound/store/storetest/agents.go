// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Agents checks persistence and ordered outbox delivery against an empty store.
func Agents(t *testing.T, store port.AgentStore) {
	t.Helper()
	ctx := t.Context()
	spec := exampleSpec()
	request, err := store.SaveRequest(ctx, execution.LaunchRequest{ID: "", Project: "", Spec: spec})
	must(t, err)
	savedRequest, err := store.Request(ctx, request.ID)
	must(t, err)
	check(t, "alr", request.ID, request.Project, request, savedRequest)

	var attempt execution.AgentLaunch

	attempt.Spec = spec
	attempt.RequestID = request.ID
	launch, err := store.SaveLaunch(ctx, attempt)
	must(t, err)

	checkRejected(t, store, launch)

	phases := []execution.Phase{
		execution.Placing,
		execution.Provisioning,
		execution.Running,
		execution.Stopping,
		execution.Ended,
	}

	const extraRecords = 6

	changes := make([]any, 0, len(phases)+extraRecords)

	changes = append(changes, request, launch)
	for _, phase := range phases {
		launch.Phase = phase
		if phase == execution.Ended {
			launch.Outcome = execution.Failed
			launch.Reason = execution.UsageLimit
		}

		launch, err = store.SaveLaunch(ctx, launch)
		must(t, err)

		changes = append(changes, launch)
	}

	savedLaunch, err := store.Launch(ctx, launch.ID)
	must(t, err)
	check(t, "al", launch.ID, launch.Project, launch, savedLaunch)
	attempt.Spec.Predecessor = launch.ID
	next, err := store.SaveLaunch(ctx, attempt)
	must(t, err)
	busy, idle := workloadRoundTrip(t, store, launch, next)
	profile := profileRoundTrip(t, store)
	checkEvents(t, store, append(changes, next, busy, idle, profile))
}

func workloadRoundTrip(
	t *testing.T,
	store port.AgentStore,
	launch, next execution.AgentLaunch,
) (execution.Workload, execution.Workload) {
	t.Helper()
	ctx := t.Context()
	workload, err := store.SaveWorkload(ctx, execution.Workload{
		ID: "", Project: "", Type: "",
		Generation: 0, Releasing: false, Released: false,
		LaunchIDs: []string{launch.ID, next.ID},
		Workspace: execution.WorkspaceStatus{
			Repository: launch.Spec.Repository,
			StartSHA:   "abc",
			Busy:       true,
		},
	})
	must(t, err)

	if workload.Type != execution.Agent {
		t.Fatal(workload.Type)
	}

	savedWorkload, err := store.Workload(ctx, workload.ID)
	must(t, err)
	check(t, "workload", workload.ID, workload.Project, workload, savedWorkload)
	idle := workload
	idle.Workspace.Busy = false
	_, err = store.SaveWorkload(ctx, idle)
	must(t, err)
	savedWorkload, err = store.Workload(ctx, idle.ID)
	must(t, err)
	check(t, "workload", idle.ID, idle.Project, idle, savedWorkload)

	return workload, idle
}

func profileRoundTrip(t *testing.T, store port.AgentStore) llm.CredentialProfile {
	t.Helper()

	now := time.Unix(0, 0).UTC()
	profile, err := store.SaveProfile(t.Context(), llm.CredentialProfile{
		ID: "", Project: "",
		Provider:      "provider",
		Account:       "work",
		CredentialRef: "key",
		BlockedUntil:  now.Add(time.Hour),
		Capacity: []llm.CapacityWindow{
			{
				Name:        "5h",
				Source:      "headers",
				Utilization: 1,
				ResetAt:     now.Add(time.Hour),
				ObservedAt:  now,
			},
		},
	})
	must(t, err)

	earlier := profile
	earlier.BlockedUntil = now
	_, err = store.SaveProfile(t.Context(), earlier)
	must(t, err)
	got, err := store.Profile(t.Context(), profile.ID)
	must(t, err)
	check(t, "cp", profile.ID, profile.Project, profile, got)

	return profile
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, kind, id, project string, want, got any) {
	t.Helper()

	if !regexp.MustCompile("^"+kind+"_[0-7][0-9a-hjkmnp-tv-z]{25}$").MatchString(id) ||
		project != "default" ||
		!reflect.DeepEqual(want, got) {
		t.Fatalf("%s: got %#v, want %#v", kind, got, want)
	}
}

func checkEvents(t *testing.T, store port.AgentStore, changes []any) {
	t.Helper()

	var seq int64
	for _, change := range changes {
		event, err := store.Outbox(t.Context(), seq)
		must(t, err)
		expected, err := json.Marshal(change)
		must(t, err)

		if event.Body != string(expected) || event.Project != "default" || event.Seq <= seq {
			t.Fatalf("unexpected event %#v", event)
		}

		seq = event.Seq
	}

	_, err := store.Outbox(t.Context(), seq)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected no more changes, got %v", err)
	}
}

func checkRejected(t *testing.T, store port.AgentStore, launch execution.AgentLaunch) {
	t.Helper()

	ctx := t.Context()
	if launch.Phase != execution.Queued {
		t.Fatal(launch.Phase)
	}

	invalid := launch
	invalid.Phase = execution.Running

	_, err := store.SaveLaunch(ctx, invalid)
	if !errors.Is(err, execution.ErrTransition) {
		t.Fatalf("invalid update: %v", err)
	}

	savedLaunch, err := store.Launch(ctx, launch.ID)
	must(t, err)
	check(t, "al", launch.ID, launch.Project, launch, savedLaunch)
}

func exampleSpec() execution.LaunchSpec {
	const cores, memory, disk = 2, 1024, 4096

	return execution.LaunchSpec{
		Predecessor:  "",
		WorkKey:      "issue",
		QueueTimeout: time.Minute,
		Kind:         "exec",
		Harness:      "codex",
		Model:        "model",
		Effort:       "high",
		Account:      "work",
		RunUser:      "agent",
		Repository:   "org/repo",
		Ref:          "main",
		PromptRef:    "prompt.md",
		ContextFiles: []execution.ContextFile{{Name: "issue", ArtifactRef: "file"}},
		Outputs:      []string{"patch", "report"},
		Image:        "image",
		Timeout:      time.Hour,
		Resources: workload.Resources{
			VCPUs:       cores,
			MemoryBytes: memory,
			DiskBytes:   disk,
			Arch:        "arm64",
			Docker:      true,
		},
	}
}
