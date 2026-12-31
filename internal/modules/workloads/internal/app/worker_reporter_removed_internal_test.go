// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// disk is the worker's folder. A save of a new ID fails as often as broken says.
type disk struct {
	saved  record
	broken int
}

type record struct {
	id  string
	run int64
}

// open is an instance of the worker's program, as workeridentity does it.
func (d *disk) open(context.Context) (*Identity, error) {
	d.saved.run++
	identity := &Identity{
		ID: d.saved.id, Run: d.saved.run, Renew: nil, Close: func() error { return nil },
	}
	identity.Renew = func() error {
		if d.broken > 0 {
			d.broken--

			return os.ErrPermission
		}

		d.saved = record{d.saved.id + "+", 1}
		identity.ID, identity.Run = d.saved.id, d.saved.run

		return nil
	}

	return identity, nil
}

// registry is the server: each removed ID stays removed.
type registry struct {
	disk     *disk
	removed  map[string]bool
	always   bool // It says removed to every ID.
	removeAt int  // It removes the ID of the report with this number.

	start   time.Time
	reports []workloads.Report
	began   []time.Duration
	unsaved int // Reports with an ID or a run that wasn't on the disk.
}

func (r *registry) TotalMemory() (uint64, error) { return memory, nil }

func (r *registry) Report(_ context.Context, report workloads.Report) (workloads.Answer, error) {
	r.reports, r.began = append(r.reports, report), append(r.began, time.Since(r.start))
	if report.ID != r.disk.saved.id || report.Run != r.disk.saved.run {
		r.unsaved++
	}

	var none workloads.Answer

	if len(r.reports) == r.removeAt {
		r.removed[report.ID] = true
	}

	if r.always || r.removed[report.ID] {
		return none, workloads.ErrRemoved
	}

	return none, nil
}

func run(t *testing.T, server *registry, length time.Duration) string {
	t.Helper()

	var lines strings.Builder

	ctx, cancel := context.WithTimeout(t.Context(), length)
	defer cancel()

	reporter := Reporter{
		Name:       workerName,
		Version:    devVersion,
		Platform:   onLinux,
		Computer:   server,
		Hypervisor: hypervisorOf(onLinux),
		Faults:     faultNames{},
		Sender:     server,
		Folders:    noFolders{Taking: nil},
		Ends:       newStandIn(),
		Reserve:    workloads.WorkerResources{CPUs: 0, MemoryBytes: 0, Workloads: 0},
		Open:       server.disk.open,
		Busy:       nil,
	}
	reporter.Run(ctx, slog.New(slog.NewTextHandler(&lines, nil)))

	return lines.String()
}

func newRegistry() *registry {
	return &registry{
		disk: &disk{record{"worker", 0}, 0}, removed: map[string]bool{}, always: false,
		removeAt: 0,
		start:    time.Now(), reports: nil, began: nil, unsaved: 0,
	}
}

// Liveness: a removed worker reports a new ID at once, with run 1 and sequence 1.
func TestRemovedRegistersAnew(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := newRegistry()
		server.removed["worker"] = true

		text := run(t, server, 15*time.Second)

		got := make([]string, 0, len(server.reports))
		for i, report := range server.reports {
			got = append(got, report.ID+" "+strconv.FormatInt(report.Run, 10)+" "+
				strconv.Itoa(report.Sequence)+" "+server.began[i].String())
		}

		want := []string{"worker 1 1 0s", "worker+ 1 1 0s", "worker+ 1 2 10s"}
		if !slices.Equal(got, want) || server.unsaved != 0 ||
			!strings.Contains(text, "the server removed this worker") {
			t.Errorf("got %q, %d unsaved: %s", got, server.unsaved, text)
		}
	})
}

// Safety: a server that removes each new ID gets one extra report at once, and then one
// every ten seconds.
func TestAlwaysRemoved(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := newRegistry()
		server.always = true

		run(t, server, 35*time.Second)

		want := []time.Duration{0, 0, 10 * time.Second, 20 * time.Second, 30 * time.Second}
		if !slices.Equal(server.began, want) || server.unsaved != 0 {
			t.Errorf("reports at %v, %d unsaved", server.began, server.unsaved)
		}
	})
}

// Safety: while the new ID can't be saved, the worker sends nothing. Liveness: it tries
// every ten seconds, and reports once it has saved one.
func TestNewIDNotSaved(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := newRegistry()
		server.removed["worker"], server.disk.broken = true, 2

		text := run(t, server, 21*time.Second)

		want := []time.Duration{0, 20 * time.Second}
		if !slices.Equal(server.began, want) || server.unsaved != 0 ||
			server.reports[1].ID != "worker+" || !strings.Contains(text, "permission denied") {
			t.Errorf("reports at %v, %d unsaved: %s", server.began, server.unsaved, text)
		}

		stopped := newRegistry()
		stopped.always, stopped.disk.broken = true, 100

		run(t, stopped, 25*time.Second)

		if len(stopped.reports) != 1 {
			t.Errorf("a worker that can't save sent %+v", stopped.reports)
		}
	})
}

// Safety: over any order of reports, removals and restarts of the worker, a removed ID
// never comes back, and no report has an ID that isn't saved. Liveness: after an instance,
// the worker reports with an ID that isn't removed.
func TestRemovals(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		steps := rapid.SliceOfN(
			rapid.SampledFrom([]string{"run", removeStep, "while running", "break"}), 1, 12,
		).Draw(trial, "steps")

		synctest.Test(t, func(t *testing.T) {
			server := newRegistry()
			length := time.Minute + time.Duration(len(steps))*interval

			for _, step := range steps {
				before := len(server.reports)
				server.take(step)

				if step != "run" {
					continue
				}

				run(t, server, length)
				server.checkLast(trial, before)
			}

			if stale := server.stale(); stale != 0 || server.unsaved != 0 {
				trial.Fatalf("%d old IDs, %d unsaved: %+v", stale, server.unsaved, server.reports)
			}
		})
	})
}

// take is what happens between two instances of the worker.
func (r *registry) take(step string) {
	switch step {
	case removeStep:
		r.removed[r.disk.saved.id] = true
	case "while running":
		r.removeAt = len(r.reports) + 2
	case "break":
		r.disk.broken++
	}
}

// checkLast wants a new report, the last one with an ID that isn't removed.
func (r *registry) checkLast(trial *rapid.T, before int) {
	if len(r.reports) == before || r.removed[r.reports[len(r.reports)-1].ID] {
		trial.Fatalf("after %d reports: %+v", before, r.reports)
	}
}

// stale counts the reports of an ID after the worker had already reported a newer one.
func (r *registry) stale() int {
	count := 0

	for i, report := range r.reports {
		later := slices.ContainsFunc(r.reports[:i], func(before workloads.Report) bool {
			return before.ID == report.ID+"+"
		})
		if later {
			count++
		}
	}

	return count
}
