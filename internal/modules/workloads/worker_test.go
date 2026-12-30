// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

const dev, ready, release = "dev", "true", "v0.1.0"

// history is the model of one worker: what it last said, and how long ago.
type history struct {
	record workloads.WorkerRecord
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
					time.Millisecond, 10 * time.Second, workloads.Silence, time.Hour,
				}).Draw(run, "pause"))
			},
			"": func(run *rapid.T) {
				got := state.record.ConditionAt(state.now, state.server)
				want := workloads.Condition{Status: ready, Reason: ""}

				switch {
				case state.now.Sub(state.record.ReportedAt) > 30*time.Second:
					want = workloads.Condition{Status: "unknown", Reason: "NoReports"}
				case state.record.Version != state.server:
					want = workloads.Condition{Status: "false", Reason: "VersionMismatch"}
				case state.record.NotReadyReason != "":
					want = workloads.Condition{Status: "false", Reason: state.record.NotReadyReason}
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

	var record workloads.WorkerRecord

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
		if workloads.VersionMatches(pair[0], pair[1]) {
			t.Errorf("%q matches %q", pair[0], pair[1])
		}
	}

	if !workloads.VersionMatches(dev, dev) {
		t.Error("dev doesn't match dev")
	}
}

func TestLabels(t *testing.T) {
	t.Parallel()

	var record workloads.WorkerRecord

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

	var record workloads.WorkerRecord

	record.ReportedAt, record.Version, record.NotReadyReason = now, "v1", "DiskFull"
	record.NotPollingSince = now

	for _, row := range []struct {
		age             time.Duration
		server          string
		status, because string
	}{
		{0, "v1", workloads.ReadyFalse, workloads.NotPolling},
		{0, "v2", workloads.ReadyFalse, workloads.VersionMismatch},
		{time.Minute, "v1", workloads.ReadyUnknown, workloads.NoReports},
	} {
		got := record.ConditionAt(now.Add(row.age), row.server)
		if got != (workloads.Condition{Status: row.status, Reason: row.because}) {
			t.Errorf("after %s with %s: got %+v", row.age, row.server, got)
		}
	}
}

const (
	network = "network"
	home    = "home"
	ownLast = "hypervisor"
)

// Safety: a person can't set or remove a label of the worker, and keys and values have
// their form.
func TestLabelChange(t *testing.T) {
	t.Parallel()

	long := "a" + strings.Repeat("b", 62)

	for _, test := range []struct {
		change workloads.LabelChange
		valid  bool
	}{
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: network, Value: home}, true},
		{workloads.LabelChange{Op: workloads.LabelReplace, Key: "a.b_c-1", Value: "A.b_c-1"}, true},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: long, Value: long}, true},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: network, Value: ""}, true},
		{workloads.LabelChange{Op: workloads.LabelRemove, Key: network, Value: ""}, true},
		{workloads.LabelChange{Op: workloads.LabelRemove, Key: network, Value: home}, false},
		{workloads.LabelChange{Op: "test", Key: network, Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: "os", Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelReplace, Key: "architecture", Value: "mips"}, false},
		{workloads.LabelChange{Op: workloads.LabelRemove, Key: ownLast, Value: ""}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: "", Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: "Network", Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: "1a", Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: "a/b", Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: long + "c", Value: home}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: network, Value: long + "c"}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: network, Value: "a b"}, false},
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: network, Value: "home\n"}, false},
	} {
		err := test.change.Check()
		if test.valid != (err == nil) || err != nil && !errors.Is(err, workloads.ErrInvalidLabel) {
			t.Errorf("%q: %v", test.change, err)
		}
	}
}

// Safety: the room for workloads is never negative and never more than the
// computer has, also with a reserve as large as the computer or larger.
func TestLess(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		draw := func(name string, most int64) workloads.WorkerResources {
			return workloads.WorkerResources{
				CPUs: int(rapid.Int64Range(0, min(most, 70000)).Draw(run, name+" cpus")),
				MemoryBytes: rapid.OneOf(rapid.Just(int64(0)), rapid.Just(most),
					rapid.Int64Range(0, most)).Draw(run, name+" memory"),
				Workloads: 1,
			}
		}
		capacity := draw("capacity", rapid.Int64Range(0, math.MaxInt64).Draw(run, "size"))

		for _, reserve := range []workloads.WorkerResources{
			{CPUs: 0, MemoryBytes: 0, Workloads: 0},
			capacity,
			{CPUs: capacity.CPUs + 1, MemoryBytes: math.MaxInt64, Workloads: 0},
			draw("reserve", math.MaxInt64),
		} {
			room := capacity.Less(reserve)
			want := workloads.WorkerResources{
				CPUs:        max(capacity.CPUs-reserve.CPUs, 0),
				MemoryBytes: max(capacity.MemoryBytes-reserve.MemoryBytes, 0),
				Workloads:   1,
			}

			if room != want || room.CPUs < 0 || room.CPUs > capacity.CPUs ||
				room.MemoryBytes < 0 || room.MemoryBytes > capacity.MemoryBytes {
				run.Fatalf("%+v less %+v is %+v", capacity, reserve, room)
			}
		}
	})
}

func TestNewer(t *testing.T) {
	t.Parallel()

	type pair [2]int64

	newer := func(a, b pair) bool { return workloads.Newer(a[0], a[1], b[0], b[1]) }

	rapid.Check(t, func(run *rapid.T) {
		draw := func() pair {
			return pair{rapid.Int64().Draw(run, "run"), rapid.Int64().Draw(run, "sequence")}
		}
		first, second, third := draw(), draw(), draw()

		for _, other := range []pair{
			first, second,
			{first[0], math.MinInt64},
			{first[0], math.MaxInt64},
			{math.MinInt64, math.MaxInt64},
			{math.MaxInt64, math.MinInt64},
		} {
			order := slices.Compare(first[:], other[:])
			if newer(first, other) != (order > 0) || newer(other, first) != (order < 0) {
				run.Fatalf("wrong order for %v and %v", first, other)
			}
		}

		if newer(first, second) && newer(second, third) && !newer(first, third) {
			run.Fatalf("not transitive for %v, %v, %v", first, second, third)
		}
	})
}

func TestValidWorkerName(t *testing.T) {
	t.Parallel()

	if !workloads.ValidWorkerName("alpha") || workloads.ValidWorkerName("Bad") {
		t.Fatal("ValidWorkerName mismatch")
	}
}
