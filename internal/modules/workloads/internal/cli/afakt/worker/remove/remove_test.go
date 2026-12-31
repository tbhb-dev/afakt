// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package remove_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/remove"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
	workloadsapi "go.tbhb.dev/afakt/sdk/go/workloads"
)

const idA = "worker_a"

// held is one worker of the server.
type held struct {
	id, name string
	revision int
	// workloads are what the server has on the worker.
	workloads []workloads.HeldWorkload
}

// server answers as the real one does: a name or an ID finds a worker, and only its
// current tag removes it.
type server struct {
	workers []*held
	before  []func(*server) // Somebody else, before each removal.
	reads   []string
}

func serving(workers ...*held) *server { return &server{workers, nil, nil} }

func (w *held) tag() string { return w.id + ":" + strconv.Itoa(w.revision) }

func missing() error { return cli.NewCodeError("worker-not-found", "no such worker") }

func (s *server) Worker(_ context.Context, ref string) (workers.Worker, string, error) {
	var found workers.Worker

	s.reads = append(s.reads, ref)

	index := s.find(ref)
	if index < 0 {
		return found, "", missing()
	}

	one := s.workers[index]
	found.Id, found.Name, found.Status.ReportedAt = one.id, one.name, "2026-12-29T17:00:00Z"
	found.Workloads = listed(one.workloads)

	return found, one.tag(), nil
}

func (s *server) DeleteWorker(
	_ context.Context, identifier, tag string, force bool,
) (workers.WorkerRemoval, error) {
	var removed workers.WorkerRemoval

	if len(s.before) > 0 {
		next := s.before[0]
		s.before = s.before[1:]
		next(s)
	}

	index := s.find(identifier)

	switch {
	case index < 0:
		return removed, missing()
	case s.workers[index].tag() != tag:
		return removed, cli.NewCodeError("revision-mismatch", "the worker changed")
	case len(s.workers[index].workloads) > 0 && !force:
		return removed, refusal(s.workers[index].workloads)
	}

	removed.Workloads = *listed(s.workers[index].workloads)

	s.workers = slices.Delete(s.workers, index, index+1)

	return removed, nil
}

func (s *server) names() []string {
	found := make([]string, 0, len(s.workers))
	for _, one := range s.workers {
		found = append(found, one.id+" "+one.name)
	}

	return found
}

func (s *server) find(ref string) int {
	return slices.IndexFunc(s.workers, func(w *held) bool { return w.id == ref || w.name == ref })
}

func execute(t *testing.T, stand *server, args ...string) (int, string) {
	t.Helper()

	var output strings.Builder

	cmd := remove.NewCmdRemove(remove.Options{
		Connect: func() (remove.Server, error) { return stand, nil },
	}, remove.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	cmd.SetOut(&output)
	cmd.SetErr(&output)

	var mode cli.OutputMode // Plain text.

	status := cli.Exit(cmd.ExecuteContext(t.Context()), &output, mode)

	return status, output.String()
}

const (
	name     = "studio"
	keptName = "worker_a " + name
	newName  = "worker_b " + name
	said     = "A worker that still runs registers again, with a new ID and without its " +
		"cordon and the labels that people gave it.\n"
	which = "the worker studio (worker_a, last report 2026-12-29T17:00:00Z). "
)

func studio() *held { return &held{idA, name, 1, nil} }

func changed(s *server) { s.workers[0].revision++ }

func gone(s *server) { s.workers = s.workers[1:] }

// replaced is a new worker that takes the name of a removed one.
func replaced(s *server) { s.workers[0] = &held{"worker_b", name, 1, nil} }

func TestRemove(t *testing.T) {
	t.Parallel()

	lost := "error: worker-not-found: Somebody else has removed " + which[:len(which)-2] +
		" meanwhile, so this command removed nothing.\n"

	for title, test := range map[string]struct {
		args, output string
		status       int
		before       []func(*server)
		left         []string
	}{
		"removes":   {name, "Removed " + which + said, 0, nil, nil},
		"by ID":     {idA, "Removed " + which + said, 0, nil, nil},
		"dry run":   {name + " --dry-run", "Would remove " + which + said, 0, nil, []string{keptName}},
		"unknown":   {"attic", "error: worker-not-found: no such worker\n", 1, nil, []string{keptName}},
		"changed":   {name, "Removed " + which + said, 0, []func(*server){changed}, nil},
		"gone":      {name, lost, 1, []func(*server){gone}, nil},
		"name took": {name, lost, 1, []func(*server){replaced}, []string{newName}},
		"changes twice": {
			"studio", "error: revision-mismatch: the worker changed\n", 1,
			[]func(*server){changed, changed},
			[]string{keptName},
		},
		"changes, then a new one takes the name": {
			name, lost, 1, []func(*server){changed, replaced}, []string{newName},
		},
	} {
		stand := serving(studio())
		stand.before = test.before

		status, output := execute(t, stand, strings.Fields(test.args)...)
		if status != test.status || output != test.output ||
			!slices.Equal(stand.names(), test.left) {
			t.Errorf("%s: %d %q, left %q", title, status, output, stand.names())
		}
	}
}

// change is the step that gives the worker another revision.
const change = "change"

// others are what somebody else can do between a read and a removal.
func others() map[string]func(*server) {
	return map[string]func(*server){
		change: func(s *server) {
			if len(s.workers) > 0 {
				changed(s)
			}
		},
		"replace": func(s *server) { s.workers = []*held{{"worker_b", name, 1, nil}} },
		"none":    func(*server) {},
	}
}

// check returns what's wrong after the command, or "".
func (s *server) check(steps []string, dry bool, status int) string {
	// A new worker takes the name before the first removal, or before the second one
	// that a change before the first one causes.
	taken := slices.Index(steps, "replace")
	stays := !dry && (taken == 0 || taken == 1 && steps[0] == change)

	switch {
	case s.byName() != 1:
		return "looked up the name again"
	case stays && !slices.Equal(s.names(), []string{newName}):
		return "removed the new worker"
	case dry && (status != 0 || !slices.Equal(s.names(), []string{keptName})):
		return "a dry run changed something"
	}

	return ""
}

// byName counts the reads that looked up the name.
func (s *server) byName() int {
	count := 0

	for _, ref := range s.reads {
		if ref == name {
			count++
		}
	}

	return count
}

// Safety: over any order of changes by others, the command looks up the name once, and
// removes no worker but the one that it found then. --dry-run removes none.
func TestKeepsToTheID(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		stand := serving(studio())
		steps := rapid.SliceOfN(rapid.SampledFrom([]string{change, "replace", "none"}), 0, 3).
			Draw(run, "others")

		for _, step := range steps {
			stand.before = append(stand.before, others()[step])
		}

		args := []string{name}
		dry := rapid.Bool().Draw(run, "dry run")

		if dry {
			args = append(args, "--dry-run")
		}

		status, output := execute(t, stand, args...)
		if wrong := stand.check(steps, dry, status); wrong != "" {
			run.Fatalf("%s: %v %v: %d %q, left %q, read %q", wrong, args, steps, status, output,
				stand.names(), stand.reads)
		}
	})
}

// listed is the view's list of workloads, as the API's type.
func listed(held []workloads.HeldWorkload) *workers.WorkerWorkloads {
	list := &workers.WorkerWorkloads{Total: len(held), Items: nil}

	for _, one := range held {
		var item workers.WorkerWorkload

		item.Id, item.Status.Phase = one.ID, workloadsapi.WorkloadStatusPhaseFinished
		if one.Name != "" {
			item.Name = &one.Name
		}

		list.Items = append(list.Items, item)
	}

	return list
}

func refusal(found []workloads.HeldWorkload) error {
	held := workloads.Held{Workloads: found, Total: len(found)}

	return fmt.Errorf("%w: %w", cli.NewCodeError("worker-has-workloads", "refused"),
		&workloads.HasWorkloadsError{Held: held})
}

// A worker with workloads stays without --force. The command lists them, also
// with --dry-run, and no name reaches the terminal as it is.
func TestRemoveWithWorkloads(t *testing.T) {
	t.Parallel()

	stuck := []workloads.HeldWorkload{
		{ID: "workload_1", Name: "bu\x1bild", Phase: workloads.WorkloadFinished},
		{ID: "workload_2", Name: "", Phase: workloads.WorkloadFinished},
	}
	stand := serving(&held{idA, name, 1, stuck})

	// The commands run in this order on the same server.
	for _, row := range []struct {
		args         string
		status, left int
		says         []string
	}{
		{name, 1, 1, []string{
			"Workloads on the worker (2):\n", "  workload_2  -  finished\n",
			"error: worker-has-workloads: The server still has",
		}},
		{name + " --dry-run", 0, 1, []string{
			"Workloads on the worker (2):\n", "Would not remove the worker studio",
		}},
		{name + " --dry-run --force", 0, 1, []string{
			"Would remove the worker studio", "mark these workloads as lost",
		}},
		{name + " --force", 0, 0, []string{
			"Removed the worker studio", "still on the computer of studio",
		}},
	} {
		status, output := execute(t, stand, strings.Fields(row.args)...)

		missing := slices.ContainsFunc(row.says, func(part string) bool {
			return !strings.Contains(output, part)
		})
		if status != row.status || len(stand.names()) != row.left || missing ||
			strings.ContainsRune(output, '\x1b') {
			t.Errorf("%s: got %d %q", row.args, status, output)
		}
	}
}

// A long list stops at the limit, and says how to see the rest. The removal still
// takes every workload.
func TestRemoveLimitsTheList(t *testing.T) {
	t.Parallel()

	stuck := make([]workloads.HeldWorkload, 31)
	for number := range stuck {
		stuck[number] = workloads.HeldWorkload{
			ID: fmt.Sprintf("workload_%d", number), Name: "", Phase: workloads.WorkloadFinished,
		}
	}

	stand := serving(&held{idA, name, 1, stuck})

	for _, row := range []struct {
		args          string
		status, shown int
		says          string
	}{
		{name, 1, 30, "Showing 30 of 31 workloads. Use --limit 31 to show all.\n"},
		{name + " --dry-run --limit=1", 0, 1, "Showing 1 of 31 workloads."},
		{name + " --dry-run --limit=31", 0, 31, "Workloads on the worker (31):\n"},
		{name + " --limit=0", 1, 0, "--limit must be at least 1"},
		{name + " --force --limit=2", 0, 2, "Showing 2 of 31 workloads."},
	} {
		status, output := execute(t, stand, strings.Fields(row.args)...)
		if status != row.status || strings.Count(output, "  workload_") != row.shown ||
			!strings.Contains(output, row.says) ||
			strings.Contains(output, "Showing") != (row.shown > 0 && row.shown < len(stuck)) {
			t.Errorf("%s: got %d %q", row.args, status, output)
		}
	}
}
