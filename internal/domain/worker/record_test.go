// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"maps"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

const dev, ready, release = "dev", "true", "v0.1.0"

// history is the model of one worker: what it last said, and how long ago.
type history struct {
	record worker.Record
	now    time.Time
	server string
}

// Safety: over any order of reports, updates of the server and pauses, a silent worker is
// unknown, one of another version isn't ready, and otherwise the worker's own statement
// counts. Liveness: a report brings that statement back at once.
func TestConditions(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		versions := rapid.SampledFrom([]string{dev, release, "v0.2.0"})
		reasons := rapid.SampledFrom([]string{"", "TakesNoLaunchesYet", "NoHypervisor"})

		var state history

		state.now, state.server = time.Unix(1_000_000, 0), dev
		report := func(run *rapid.T) {
			state.record.ReportedAt = state.now
			state.record.Version = versions.Draw(run, "version")
			state.record.NotReadyReason = reasons.Draw(run, "reason")
		}
		report(run)

		run.Repeat(map[string]func(*rapid.T){
			"report": report,
			"update": func(run *rapid.T) { state.server = versions.Draw(run, "server") },
			"pause": func(run *rapid.T) {
				state.now = state.now.Add(rapid.SampledFrom([]time.Duration{
					time.Millisecond, 10 * time.Second, worker.Silence, time.Hour,
				}).Draw(run, "pause"))
			},
			"": func(run *rapid.T) {
				got := state.record.ConditionAt(state.now, state.server)
				want := worker.Condition{Status: ready, Reason: ""}

				switch {
				case state.now.Sub(state.record.ReportedAt) > 30*time.Second:
					want = worker.Condition{Status: "unknown", Reason: "NoReports"}
				case state.record.Version != state.server:
					want = worker.Condition{Status: "false", Reason: "VersionMismatch"}
				case state.record.NotReadyReason != "":
					want = worker.Condition{Status: "false", Reason: state.record.NotReadyReason}
				}

				if got != want {
					run.Fatalf("%+v: got %+v, want %+v", state, got, want)
				}
			},
		})
	})
}

// At exactly 30 seconds the worker still counts as reporting.
func TestSilenceEdge(t *testing.T) {
	t.Parallel()

	var record worker.Record

	record.Version, record.ReportedAt = dev, time.Unix(100, 0)

	for _, test := range []struct {
		after time.Duration
		want  string
	}{
		{-time.Hour, ready},
		{30 * time.Second, ready},
		{30*time.Second + time.Nanosecond, "unknown"},
	} {
		got := record.ConditionAt(record.ReportedAt.Add(test.after), dev)
		if got.Status != test.want {
			t.Errorf("after %s: %+v, want %s", test.after, got, test.want)
		}
	}
}

// Only the same text is the same version.
func TestVersionMatches(t *testing.T) {
	t.Parallel()

	for _, pair := range [][2]string{
		{dev, release}, {release, dev}, {release, release + "+a"}, {release, "0.1.0"},
	} {
		if worker.VersionMatches(pair[0], pair[1]) {
			t.Errorf("%q matches %q", pair[0], pair[1])
		}
	}

	if !worker.VersionMatches(dev, dev) {
		t.Error("dev doesn't match dev")
	}
}

func TestLabels(t *testing.T) {
	t.Parallel()

	var record worker.Record

	record.OS, record.Architecture, record.Hypervisor = "linux", "arm64", ""
	want := map[string]string{"os": "linux", "architecture": "arm64", "hypervisor": ""}

	if got := record.Labels(); !maps.Equal(got, want) {
		t.Errorf("without set labels: %v", got)
	}

	record.UserLabels = map[string]string{"network": "home", "os": "plan9", "hypervisor": "x"}
	want["network"] = "home"

	if got := record.Labels(); !maps.Equal(got, want) || record.UserLabels["os"] != "plan9" {
		t.Errorf("with set labels: %v, set %v", got, record.UserLabels)
	}
}

// The server's mark counts before the worker's own reason, and after silence
// and another version.
func TestConditionNotPolling(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	var record worker.Record

	record.ReportedAt, record.Version, record.NotReadyReason = now, "v1", "DiskFull"
	record.NotPollingSince = now

	for _, row := range []struct {
		age             time.Duration
		server          string
		status, because string
	}{
		{0, "v1", worker.ReadyFalse, worker.NotPolling},
		{0, "v2", worker.ReadyFalse, worker.VersionMismatch},
		{time.Minute, "v1", worker.ReadyUnknown, worker.NoReports},
	} {
		got := record.ConditionAt(now.Add(row.age), row.server)
		if got != (worker.Condition{Status: row.status, Reason: row.because}) {
			t.Errorf("after %s with %s: got %+v", row.age, row.server, got)
		}
	}
}
