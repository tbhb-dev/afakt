// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

func TestShortDuration(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		duration time.Duration
		want     string
	}{
		{30 * time.Minute, "30m"},
		{90 * time.Minute, "1h30m"},
		{90 * time.Second, "1m30s"},
		{time.Hour, "1h"},
		{time.Hour + time.Second, "1h1s"},
		{1500 * time.Millisecond, "1s500ms"},
		{time.Nanosecond, "1ms"},
	} {
		if got := shortDuration(row.duration); got != row.want {
			t.Errorf("%s: got %q, want %q", row.duration, got, row.want)
		}
	}
}

// Each state's answer matches its schema and has the fields that have a value, and
// no others. An exit code of zero is a value.
func TestStartViewStates(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		t.Fatal(err)

		return
	}

	for _, row := range startViews() {
		checkStartView(t, checker, row)
	}
}

func checkStartView(t *testing.T, checker *wirecheck.Checker, row viewCase) {
	t.Helper()

	start := row.start
	start.ID, start.WorkloadID = startID, parentID
	start.RequestKey, start.RequestDigest = "private-key", "private-digest"
	start.Age = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	view := startView(start)
	view.Command = serverv1.WorkloadCommand{}

	body, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]any

	err = json.Unmarshal(body, &fields)
	if err == nil {
		err = checker.Validate("WorkloadStart", fields)
	}

	want := append([]string{
		"command", "created_at", "exclusive", "id", "output_missing", "state", "stderr",
		"stdout", "workload_id",
	}, row.fields...)
	slices.Sort(want)

	got := slices.Sorted(maps.Keys(fields))
	if err != nil || !slices.Equal(got, want) ||
		strings.Contains(string(body), "private") || strings.Contains(string(body), "2020") {
		t.Errorf("%s: got %s, want the fields %v: %v", start.State, body, want, err)
	}

	if row.start.ExitCode != nil && fields["exit_code"] != float64(*row.start.ExitCode) {
		t.Errorf("exit code: got %v in %s", fields["exit_code"], body)
	}
}

type viewCase struct {
	start  workload.Start
	fields []string
}

func startViews() []viewCase {
	when := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	reserved := []string{"reservation", "reserved_at", "worker_id"}
	claimed := append([]string{"claimed_at"}, reserved...)

	with := func(state workload.StartState, change func(*workload.Start)) workload.Start {
		var start workload.Start

		start.State, start.CreatedAt = state, when

		if state != workload.StartHeld && state != workload.StartWaiting {
			start.WorkerID, start.Reservation = "worker_01kc000000e008000000000001", 2
			start.ReservedAt = when
		}

		if state == workload.StartClaimed || state == workload.StartEnded {
			start.ClaimedAt = when
		}

		if change != nil {
			change(&start)
		}

		return start
	}

	ended := with(workload.StartEnded, func(start *workload.Start) {
		start.StartedAt, start.FinishedAt, start.EndedAt = when, when, when
		start.StopRequestedAt, start.StopReason = when, "user-request"
		start.Outcome, start.Reason, start.ExitCode = workload.Stopped, "user-request", new(143)
	})
	known := with(workload.StartClaimed, func(start *workload.Start) {
		start.Outcome, start.ExitCode = workload.Succeeded, new(0)
	})

	return []viewCase{
		{with(workload.StartHeld, nil), nil},
		{with(workload.StartWaiting, nil), nil},
		{with(workload.StartReserved, nil), reserved},
		{with(workload.StartWithdrawn, nil), nil}, // It waits.
		{with(workload.StartClaimed, nil), claimed},
		{known, append([]string{"exit_code", "outcome"}, claimed...)},
		{ended, append([]string{
			"ended_at", "exit_code", "finished_at", "outcome", "reason", "started_at",
			"stop_reason", "stop_requested_at",
		}, claimed...)},
	}
}

// A withdrawn start shows as one that waits, with the worker that didn't take it
// and the time of the next try. A reserved one shows neither.
func TestStartViewAfterARefusal(t *testing.T) {
	t.Parallel()

	retry := time.Date(2026, 12, 29, 10, 1, 0, 0, time.UTC)

	var start workload.Start

	start.State, start.WorkerID, start.Reservation = workload.StartWithdrawn, "worker_1", 2
	start.RefusedBy, start.RefusalReason, start.Refusals = "studio", "disk-full", 1
	start.ReservedAt, start.RetryAfter, start.RefusalMessage = retry, retry, "no space"

	for _, row := range []struct {
		state      workload.StartState
		has, lacks []string
	}{
		{workload.StartWithdrawn, []string{
			`"state":"waiting"`, `"retryAfter":"2026-12-29T10:01:00Z"`, `"workerName":"studio"`,
			`"reason":"disk-full"`, `"message":"no space"`, `"count":1`,
		}, []string{"worker_id", "reservation", "reserved_at"}},
		{workload.StartReserved, []string{`"worker_id":"worker_1"`}, []string{"refusal", "retryAfter"}},
	} {
		start.State = row.state

		body, err := json.Marshal(startView(start))
		if err != nil {
			t.Fatal(err)
		}

		missing := slices.ContainsFunc(row.has, func(part string) bool {
			return !strings.Contains(string(body), part)
		})
		leaked := slices.ContainsFunc(row.lacks, func(part string) bool {
			return strings.Contains(string(body), part)
		})

		if missing || leaked {
			t.Errorf("%s: got %s", row.state, body)
		}
	}
}

// A claimed start shows as unreachable after a minute of silence, and only then.
func TestStartViewUnreachable(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		state workload.StartState
		age   time.Duration
		want  bool
	}{
		{workload.StartClaimed, 50 * time.Second, false},
		{workload.StartClaimed, 61 * time.Second, true},
		{workload.StartReserved, time.Hour, false},
		{workload.StartEnded, time.Hour, false},
	} {
		var start workload.Start

		start.State, start.WorkerReportedAt = row.state, time.Now().Add(-row.age)

		view := startView(start)
		if (view.Unreachable != nil) != row.want {
			t.Errorf("%s, %s ago: got %v", row.state, row.age, view.Unreachable)
		}
	}
}
